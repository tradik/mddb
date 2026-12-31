package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
)

// The HTTP side of the access gate (SEC-019): every route is registered
// through a gatedMux, which puts httpGate in front of the handler with the
// route's rule from httpAccessRules.

// headerContentType is the Content-Type header.
const headerContentType = "Content-Type"

// routeMux is what routes are registered on: an *http.ServeMux, or a wrapper
// that gates or records them.
type routeMux interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// gatedMux registers each route behind the access gate, and a route of a
// module (GO-049) behind its switch.
type gatedMux struct {
	mux routeMux
	s   *Server
}

// gated wraps a mux so every route registered on it is gated.
func (s *Server) gated(mux routeMux) gatedMux { return gatedMux{mux: mux, s: s} }

// Handle registers h behind the gate for pattern.
func (g gatedMux) Handle(pattern string, h http.Handler) {
	// GO-049: then the module switch; GO-052: the placement router sends the
	// request to the node group holding its collections.
	g.mux.Handle(pattern, g.s.httpGate(pattern, g.s.placementRoute(pattern, g.s.featureGate(pattern, h))))
}

// HandleFunc registers h behind the gate for pattern.
func (g gatedMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	g.Handle(pattern, http.HandlerFunc(h))
}

// httpGate applies the route's rule before the handler. With auth off, and on
// the endpoints the auth middleware treats as public, it does nothing.
func (s *Server) httpGate(pattern string, next http.Handler) http.Handler {
	base := httpAccessRules[pattern]
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authOn() || s.AuthManager.isPublicEndpoint(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		rule := base.forMethod(r.Method)
		var named requestNames
		var bodyErr error
		if rule.class == accessCollection && !rule.all {
			named, bodyErr = readRequestNames(r)
			if bodyErr != nil && !errors.Is(bodyErr, errBodyNotObject) {
				writeBodyError(w, bodyErr)
				return
			}
		}
		err := s.authorize(r.Context(), rule, rule.heldTo(named))
		if bodyErr != nil && (err == nil || refusedForItsBody(err, rule, named)) {
			writeBodyError(w, bodyErr)
			return
		}
		if err != nil {
			writeAccessDenied(w, err)
			s.auditDicomRefusal(r, named.all, deniedStatus(err))
			return
		}
		s.serveAdmitted(w, r, rule, next)
	})
}

// refusedForItsBody reports whether a request whose body cannot be read is
// denied only because it names no collection: "forbidden" would send the
// caller looking for a missing permission. The request is refused all the
// same.
func refusedForItsBody(err error, rule accessRule, named requestNames) bool {
	return errors.Is(err, ErrForbidden) && len(rule.fixed) == 0 && len(named.all) == 0
}

// serveAdmitted runs an authorized collection request through the tenant's
// and the credential's request limits (GO-054), and every other request as
// it is.
func (s *Server) serveAdmitted(w http.ResponseWriter, r *http.Request, rule accessRule, next http.Handler) {
	if rule.class != accessCollection {
		next.ServeHTTP(w, r)
		return
	}
	ctx, release, err := s.admitRequest(r.Context(), rule.op)
	if err != nil {
		if !writeTenantLimit(w, err) {
			http.Error(w, `{"error":"request cancelled"}`, http.StatusRequestTimeout)
		}
		return
	}
	defer release()
	next.ServeHTTP(w, r.WithContext(ctx))
}

// hasBody reports whether r has a body a handler may decode. The Content-Type
// does not decide it, as it does not for the handlers: `curl -d '{…}'` sends
// JSON labelled application/x-www-form-urlencoded, and a JSON body labelled
// multipart/x is decoded all the same (S-01).
func hasBody(r *http.Request) bool { return r.Body != nil && r.Body != http.NoBody }

// readRequestNames reads the collections a request names, from the query
// string and from the body, which it leaves for the handler to read again.
// The body is already capped by withMaxBody (MDDB_MAX_BODY_BYTES). A body
// that is not a single JSON object is errBodyNotObject, next to the names of
// the query.
func readRequestNames(r *http.Request) (requestNames, error) {
	q := r.URL.Query()
	named := requestNames{query: q.Get("collection") != ""}
	for _, name := range append(append([]string(nil), q["collection"]...), q["collections"]...) {
		if name != "" {
			named.all = append(named.all, name)
		}
	}
	if !hasBody(r) {
		return named, nil
	}
	raw, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return named, err
	}
	body, err := readBodyCollections(raw)
	named.all = append(named.all, body.names...)
	named.body = body.collection
	return named, err
}

// requestCollections is the collections a request names, wherever it does.
func requestCollections(r *http.Request) ([]string, error) {
	named, err := readRequestNames(r)
	return named.all, err
}

// writeBodyError answers a body that could not be read: 413 over the cap,
// 400 otherwise.
func writeBodyError(w http.ResponseWriter, err error) {
	if errors.Is(err, errBodyNotObject) {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set(headerContentType, "application/json")
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = w.Write([]byte(`{"error":"request body too large"}`))
		return
	}
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`{"error":"unreadable request body"}`))
}

// writeAccessDenied answers a refusal: 401 without credentials, 403 without
// the permission.
func writeAccessDenied(w http.ResponseWriter, err error) {
	w.Header().Set(headerContentType, "application/json")
	w.WriteHeader(deniedStatus(err))
	if errors.Is(err, ErrUnauthorized) {
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		return
	}
	_, _ = w.Write([]byte(`{"error":"forbidden"}`))
}

// deniedStatus is the status a refusal is answered with.
func deniedStatus(err error) int {
	if errors.Is(err, ErrUnauthorized) {
		return http.StatusUnauthorized
	}
	return http.StatusForbidden
}

// allowed applies a rule inside a handler that authorizes itself
// (accessHandler), once it knows the collections; it answers the refusal.
func (s *Server) allowed(w http.ResponseWriter, r *http.Request, rule accessRule, names ...string) bool {
	if err := s.authorize(r.Context(), rule, names); err != nil {
		writeAccessDenied(w, err)
		return false
	}
	return true
}

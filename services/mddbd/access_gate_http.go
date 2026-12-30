package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	json "mddb/internal/jsonx"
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
		var names []string
		if rule.class == accessCollection && !rule.all {
			var err error
			if names, err = requestCollections(r); err != nil {
				writeBodyError(w, err)
				return
			}
		}
		if err := s.authorize(r.Context(), rule, names); err != nil {
			if errors.Is(err, ErrForbidden) && refusedForItsBody(r, rule, names) {
				writeAPIError(w, http.StatusBadRequest, "the request body is not a JSON object")
				return
			}
			writeAccessDenied(w, err)
			return
		}
		s.serveAdmitted(w, r, rule, next)
	})
}

// refusedForItsBody reports whether a denied request names no collection only
// because its body cannot be decoded (a form, broken JSON): the handler could
// not have served it either, and "forbidden" would send the caller looking
// for a missing permission. The request is refused all the same.
func refusedForItsBody(r *http.Request, rule accessRule, names []string) bool {
	if rule.class != accessCollection || rule.all || len(rule.fixed) > 0 ||
		strings.Join(names, "") != "" || !hasDecodableBody(r) {
		return false
	}
	raw, _ := io.ReadAll(r.Body) // requestCollections left it in memory
	var body map[string]json.RawMessage
	return len(bytes.TrimSpace(raw)) > 0 && json.Unmarshal(raw, &body) != nil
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

// hasDecodableBody reports whether r has a body a handler may decode as JSON.
//
// The Content-Type does not decide it, as it does not for the handlers:
// `curl -d '{…}'` sends JSON labelled application/x-www-form-urlencoded. Only
// multipart bodies (file uploads) are left out; their handlers resolve and
// check the collection themselves.
func hasDecodableBody(r *http.Request) bool {
	return r.Body != nil && r.Body != http.NoBody &&
		!strings.HasPrefix(strings.ToLower(r.Header.Get(headerContentType)), "multipart/")
}

// requestCollections reads the collections a request names, from the query
// string and from a JSON body, which it leaves for the handler to read again.
// The body is already capped by withMaxBody (MDDB_MAX_BODY_BYTES).
func requestCollections(r *http.Request) ([]string, error) {
	q := r.URL.Query()
	names := append(append([]string(nil), q["collection"]...), q["collections"]...)
	if !hasDecodableBody(r) {
		return names, nil
	}
	raw, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var body struct {
		Collection        string   `json:"collection"`
		SourceCollection  string   `json:"sourceCollection"`
		Collections       []string `json:"collections"`
		TargetCollections []string `json:"targetCollections"`
	}
	// A body that is not a JSON object names no collection; the handler
	// judges it. Fields of another type are left out the same way.
	_ = json.Unmarshal(raw, &body)
	names = append(names, body.Collection, body.SourceCollection)
	names = append(names, body.Collections...)
	return append(names, body.TargetCollections...), nil
}

// writeBodyError answers a body that could not be read: 413 over the cap,
// 400 otherwise.
func writeBodyError(w http.ResponseWriter, err error) {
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
	if errors.Is(err, ErrUnauthorized) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		return
	}
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`{"error":"forbidden"}`))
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

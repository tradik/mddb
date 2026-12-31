package main

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"strings"

	json "mddb/internal/jsonx"
)

// Where an alias becomes a collection (GO-044): once per request, at each
// surface's entry, before permissions are checked or a key is built.

// Field names that hold a collection, in the JSON (camelCase) and the MCP/
// gRPC (snake_case) spellings.
var (
	aliasStringFields = []string{"collection", "sourceCollection", "source_collection"}
	aliasListFields   = []string{"collections", "targetCollections", "target_collections"}
)

// resolveAliasArgs rewrites the collection fields of a decoded request. It
// reports whether anything changed.
func (a *AliasManager) resolveAliasArgs(args map[string]interface{}) bool {
	changed := false
	for _, f := range aliasStringFields {
		if v, ok := args[f].(string); ok {
			if r := a.Resolve(v); r != v {
				args[f], changed = r, true
			}
		}
	}
	for _, f := range aliasListFields {
		list, ok := args[f].([]interface{})
		if !ok {
			continue
		}
		for i, item := range list {
			if v, ok := item.(string); ok {
				if r := a.Resolve(v); r != v {
					list[i], changed = r, true
				}
			}
		}
	}
	return changed
}

// withAliases resolves aliases in an HTTP request's query string and JSON
// body, whatever the Content-Type says. An upload is no JSON object and passes
// as it is: its handler resolves the form field itself.
func (s *Server) withAliases(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Aliases.active() || keepsAliasNames(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		q := r.URL.Query()
		if c := q.Get("collection"); c != "" {
			if t := s.Aliases.Resolve(c); t != c {
				q.Set("collection", t)
				r.URL.RawQuery = q.Encode()
			}
		}
		if hasBody(r) {
			s.resolveAliasBody(r)
		}
		next.ServeHTTP(w, r)
	})
}

// keepsAliasNames reports the paths whose body must arrive as it was sent: the
// alias API names aliases on purpose, and in a file to extract or a document
// or query for /es and /qdrant a "collection" field is the client's own data
// (those two take the collection from the path and resolve it themselves).
func keepsAliasNames(path string) bool {
	return strings.HasPrefix(path, "/v1/aliases") || path == "/v1/extract/process" ||
		isESPath(path) || isQdrantPath(path)
}

// resolveAliasBody rewrites a JSON object body. A body that is not a JSON
// object is passed on as it was, for the handler to judge, and one that does
// not start like an object is not read into memory: it may be a wiki dump.
func (s *Server) resolveAliasBody(r *http.Request) {
	buffered := bufio.NewReader(r.Body)
	head, _ := buffered.Peek(buffered.Size()) // an error comes back on the next read
	head = bytes.TrimSpace(head)
	if len(head) > 0 && head[0] != '{' {
		r.Body = bodyWithReader(r.Body, buffered)
		return
	}
	raw, err := io.ReadAll(buffered)
	if err != nil {
		// The next reader meets the same error, so a body over the size cap
		// is answered 413 rather than taken for a short one.
		r.Body = bodyWithReader(r.Body, io.MultiReader(bytes.NewReader(raw), buffered))
		return
	}
	_ = r.Body.Close()
	if resolved, ok := s.Aliases.resolveAliasJSON(raw); ok {
		raw = resolved
		r.ContentLength = int64(len(raw))
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
}

// bodyWithReader is body read through reader.
func bodyWithReader(body io.Closer, reader io.Reader) io.ReadCloser {
	return struct {
		io.Reader
		io.Closer
	}{reader, body}
}

// resolveAliasJSON is raw with its aliases resolved; ok is false when raw is
// not a JSON object or names no alias.
func (a *AliasManager) resolveAliasJSON(raw []byte) (resolved []byte, ok bool) {
	var body map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	// A body with more than one value is left for the access gate to refuse.
	if !json.Valid(raw) || dec.Decode(&body) != nil || !a.resolveAliasArgs(body) {
		return nil, false
	}
	resolved, _ = json.Marshal(body) // it decoded, so it encodes
	return resolved, true
}

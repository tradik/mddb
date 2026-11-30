package main

import (
	"fmt"
	"net/http"
)

// Whether a searched collection exists (#465).
//
// A search or symbol lookup of a collection that does not exist used to
// answer 200 with an empty result, the answer of a query that matched
// nothing. Over HTTP it now answers 404 (ok writes it, see
// writeMissingCollection); over MCP, which has no status, the answer carries
// "collectionExists": false, or says so in one line. An answer about an
// existing collection stays byte for byte what it was, and an answer with
// hits needs no check at all.

// CollectionPresence is embedded in search answers. CollectionExists is nil
// (left out) unless the collection does not exist, when it is false.
type CollectionPresence struct {
	CollectionExists *bool `json:"collectionExists,omitempty"`
}

// collectionPresence is the presence to report on an answer with hits
// results from collection; "" (an answer over several collections) names
// none to report on. Only an empty answer asks the store, and the question
// costs a configuration lookup and one key seek (collectionExists), in
// either storage layout.
func (s *Server) collectionPresence(collection string, hits int) CollectionPresence {
	if hits > 0 || collection == "" || s.collectionExists(collection) {
		return CollectionPresence{}
	}
	exists := false
	return CollectionPresence{CollectionExists: &exists}
}

// Missing reports whether the answer says the collection does not exist.
func (p CollectionPresence) Missing() bool {
	return p.CollectionExists != nil && !*p.CollectionExists
}

// missingCollectionReporter is an answer that may be about a collection
// which does not exist: every type that embeds CollectionPresence.
type missingCollectionReporter interface {
	Missing() bool
}

// writeMissingCollection answers 404 when v is an answer about a collection
// that does not exist, and reports whether it did. The body does not repeat
// the name: for a tenant it is the stored name, prefix included.
func writeMissingCollection(w http.ResponseWriter, v any) bool {
	if r, is := v.(missingCollectionReporter); !is || !r.Missing() {
		return false
	}
	writeJSONError(w, http.StatusNotFound, map[string]any{"error": "collection not found", "collectionExists": false})
	return true
}

// withPresence adds the field to a projected MCP answer when it is set.
func (p CollectionPresence) withPresence(m map[string]interface{}) map[string]interface{} {
	if p.Missing() {
		m["collectionExists"] = false
	}
	return m
}

// missingCollectionLine is a line answer for a collection that does not
// exist: one line, in place of an empty list and its count.
func missingCollectionLine(collection string) string {
	return fmt.Sprintf("collection %q does not exist", collection)
}

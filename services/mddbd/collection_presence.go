package main

import "fmt"

// Whether a searched collection exists (#465).
//
// A search or symbol lookup of a collection that does not exist answers 200
// with an empty result, as it always has; an answer for a missing collection
// also carries "collectionExists": false, so a caller can tell a typo in a
// collection name from a query that matched nothing. The field is left out
// otherwise: an answer about an existing collection stays byte for byte what
// it was, and an answer with hits needs no check at all.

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

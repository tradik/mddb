package main

import "mddb/internal/storage"

// serverTTLReaper adapts *Server to ttl.Reaper, the dependency-inversion seam
// introduced in GO-015. It lets internal/ttl reap expired documents without
// importing the Server god-object.
type serverTTLReaper struct {
	s *Server
}

func (r serverTTLReaper) LoadDoc(v []byte) (*storage.Doc, error) { return loadDoc(v) }

// DeleteDocument is conditional on the revision that was found expired, so a
// document written again in the meantime is kept.
func (r serverTTLReaper) DeleteDocument(collection string, doc *storage.Doc) error {
	return r.s.deleteDocumentIf(collection, doc.Key, doc.Lang, docRevision(doc))
}

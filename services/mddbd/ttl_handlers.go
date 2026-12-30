package main

import (
	"mddb/internal/binlog"
	"mddb/internal/storage"
	"mddb/internal/ttl"
	"net/http"
	"time"

	json "mddb/internal/jsonx"

	bolt "go.etcd.io/bbolt"
)

// --- HTTP handlers ---

// SetTTLRequest represents a request to set/remove TTL on a document.
type SetTTLRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	Lang       string `json:"lang"`
	TTL        int64  `json:"ttl"` // seconds; 0 = remove TTL
}

func (s *Server) handleSetTTL(w http.ResponseWriter, r *http.Request) {
	var req SetTTLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		bad(w, err)
		return
	}
	updated, err := s.setDocumentTTL(req.Collection, req.Key, req.Lang, req.TTL)
	if err != nil {
		bad(w, err)
		return
	}
	ok(w, updated)
}

// setDocumentTTL sets or clears a document's expiry: the one implementation
// behind REST /v1/set-ttl, MCP set_ttl and gRPC SetTTL, which were three
// copies. seconds counts from now; 0 clears the expiry. The document is
// stored as every write stores it — encrypted when the collection is,
// recorded in the binlog — and the read caches drop their copy.
func (s *Server) setDocumentTTL(collection, key, lang string, seconds int64) (storage.Doc, error) {
	if collection == "" || key == "" || lang == "" {
		return storage.Doc{}, invalidInput("missing required fields: collection, key, lang")
	}
	docID := genID(collection, key, lang)
	var expiresAt int64
	if seconds > 0 {
		expiresAt = time.Now().Unix() + seconds
	}
	var updated storage.Doc
	var bo binlog.BinlogOps
	err := s.DBUpdateC(collection, bo.InTx(s.Binlog, func(tx *bolt.Tx) error {
		bDocs := tx.Bucket([]byte("docs"))
		dk := storage.DocKey(collection, docID)
		v := bDocs.Get(dk)
		if v == nil {
			return errDocNotFound
		}
		docPtr, err := loadDoc(v)
		if err != nil {
			return err
		}
		updated = *docPtr
		updated.ExpiresAt = expiresAt
		buf, err := marshalAndEncrypt(&updated, collection)
		if err == nil {
			err = putLogged(&bo, boltWrite{bDocs, "docs", dk, buf})
		}
		if err == nil {
			err = ttl.SetTx(tx, &bo, collection, docID, expiresAt)
		}
		return err
	}))
	err = bo.Settle(s.Binlog, err)
	if err != nil {
		return storage.Doc{}, err
	}
	s.invalidateDocReadCaches(collection, key, lang)
	return updated, nil
}

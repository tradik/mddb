package main

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	json "mddb/internal/jsonx"
	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

// Who may write the metadata of the imaging module.
//
// Whether a document is kept from MCP clients, from the embedding provider and
// from the model of a chat is decided by its kind, and whose images a series
// holds by its subjectId. So an ordinary write, on any transport, cannot change
// these keys (dicomOwnedMeta) in the studies, series, masks, descriptions,
// explanations, events and calculations the module stores, cannot make another document one of them, and cannot take the kind
// from a finding or a converted file. Deleting stays allowed.
//
// ownedMeta is the rule. Each place that stores a document by a request asks it
// about the version it replaces: putDocTx (add, restore, import by URL, upload,
// sync), updateDocument (update, update by filter), and the two batch cores,
// commitBatch (batch, ingest, bulk jobs, _bulk) and commitUpdate (gRPC
// UpdateBatch), which ask before the transaction and check again inside it.
//
// Exempt are the module's own writes (docWrite.dicomModule) and whatever copies
// stored bytes without being a write of a document: a follower applying the
// leader's log, restoring a backup, moving a collection, installing a corpus
// pack. Those hold what the server they come from allowed.

// dicomModuleKinds are the kinds only the module writes.
var dicomModuleKinds = []string{dicomKindStudy, dicomKindSeries, dicomKindMask, dicomKindDescription, dicomKindExplanation, dicomKindEvent, dicomKindHypothesis, dicomKindFact, dicomKindAttachment, dicomKindAnalysis}

// ownedError refuses a write. It names a key and never a value.
type ownedError struct{ message string }

func (e *ownedError) Error() string { return e.message }

var (
	errOwnedNewKind = &ownedError{"meta.kind: only the imaging module writes documents of the kinds dicomStudy, dicomSeries, dicomMask, dicomDescription, dicomExplanation, dicomEvent, dicomHypothesis, dicomFact, dicomAttachment and dicomAnalysis"}
	errOwnedKind    = &ownedError{"meta.kind of a DICOM document cannot be changed or removed: delete the document and add it again"}
	errOwnedRace    = &ownedError{"the document belongs to the imaging module, which changed it during this write: try again"}
	// errOwnedSchema stands for a schema's own message, which quotes values:
	// some of them are stored ones the client did not send.
	errOwnedSchema = errors.New("the metadata does not fit the schema of the collection")
)

// asOwnedError finds a refusal of this file in the chain of err.
func asOwnedError(err error) *ownedError {
	var refused *ownedError
	if errors.As(err, &refused) {
		return refused
	}
	return nil
}

// writeOwnedRefusal answers such a refusal with 409 and reports whether err was
// one.
func writeOwnedRefusal(w http.ResponseWriter, err error) bool {
	if asOwnedError(err) == nil {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
	return true
}

// hasKind reports whether metadata states one of the kinds.
func hasKind(meta map[string][]string, kinds []string) bool {
	return slices.ContainsFunc(meta[metaKind], func(kind string) bool { return slices.Contains(kinds, kind) })
}

// hasDicomKind reports whether metadata is that of a DICOM document.
func hasDicomKind(meta map[string][]string) bool { return hasKind(meta, dicomKinds) }

// ownedMeta is the metadata an ordinary write stores in place of stored, which
// is empty for a new document. Owned keys the write leaves out keep their
// values: a client that replaces the metadata need not send them, and an MCP
// client cannot. meta itself is not changed.
func ownedMeta(stored, meta map[string][]string) (map[string][]string, error) {
	switch {
	case !hasDicomKind(stored) && !hasKind(meta, dicomModuleKinds):
		return keepDecisionAuthor(stored, meta), nil
	case !hasKind(stored, dicomModuleKinds):
		if hasKind(meta, dicomModuleKinds) {
			return nil, errOwnedNewKind
		}
		if !slices.Equal(stored[metaKind], meta[metaKind]) {
			return nil, errOwnedKind
		}
		return keepDecisionAuthor(stored, meta), nil
	}
	kept := make(map[string][]string, len(meta)+len(dicomOwnedMeta))
	maps.Copy(kept, meta)
	for _, key := range dicomOwnedMeta {
		values, sent := meta[key]
		if sent && !slices.Equal(values, stored[key]) {
			return nil, &ownedError{fmt.Sprintf("meta.%s cannot be changed: the document belongs to the imaging module", key)}
		}
		if values, held := stored[key]; held {
			kept[key] = values
		}
	}
	return kept, nil
}

// checkMetaSchema validates what a write of one document would store. Only when
// the metadata as sent does not fit is the stored document looked at: owned keys
// that were left out may be all that is missing.
func (s *Server) checkMetaSchema(collection, key, lang string, meta map[string][]string) error {
	if s.SchemaManager == nil {
		return nil
	}
	err := s.SchemaManager.Validate(collection, meta)
	if err == nil {
		return nil
	}
	stored, loadErr := s.loadDocByRef(collection, key, lang)
	if loadErr != nil {
		return err // a new document: the message quotes what was sent
	}
	kept, refused := ownedMeta(stored.Meta, meta)
	if refused != nil {
		return refused
	}
	return s.checkKeptMeta(collection, stored.Meta, kept)
}

// checkKeptMeta validates meta, which holds the keys kept from stored.
func (s *Server) checkKeptMeta(collection string, stored, meta map[string][]string) error {
	if s.SchemaManager == nil {
		return nil
	}
	err := s.SchemaManager.Validate(collection, meta)
	if err != nil && hasDicomKind(stored) {
		return errOwnedSchema
	}
	return err
}

// ownedCheck repeats the check of a batch inside its transaction: a batch is
// prepared before, and an import may have stored one of its documents since, or
// the batch may hold one twice. A collection without DICOM documents is told
// by the metadata index, so that nothing is read again for it.
type ownedCheck struct {
	docs       *bolt.Bucket
	collection string
	holdsDicom bool
}

func newOwnedCheck(tx *bolt.Tx, metaIndex []byte, collection string) *ownedCheck {
	return &ownedCheck{tx.Bucket([]byte("docs")), collection, indexHoldsDicom(tx.Bucket(metaIndex), collection)}
}

// check refuses a prepared document that does not have the owned keys as they
// are stored now.
func (c *ownedCheck) check(docID string, meta map[string][]string) error {
	if !c.holdsDicom {
		c.holdsDicom = hasDicomKind(meta) // this one is stored next
		return nil
	}
	data := c.docs.Get(storage.DocKey(c.collection, docID))
	if data == nil {
		return nil
	}
	stored, err := loadDoc(data)
	if err != nil {
		return err
	}
	kept, err := ownedMeta(stored.Meta, meta)
	// Who decided about a finding was settled when the batch was prepared.
	if err == nil && len(withDecisionAuthor(kept, nil, nil)) != len(withDecisionAuthor(meta, nil, nil)) {
		return errOwnedRace
	}
	return err
}

// indexHoldsDicom looks for a document of a dicom kind in the metadata index.
func indexHoldsDicom(index *bolt.Bucket, collection string) bool {
	if index == nil {
		return false
	}
	return slices.ContainsFunc(dicomKinds, func(kind string) bool {
		return indexHasPrefix(index, storage.MetaKeyPrefix(collection, metaKind, kind))
	})
}

// indexHasPrefix reports whether a bucket has a key that starts with prefix.
func indexHasPrefix(index *bolt.Bucket, prefix []byte) bool {
	key, _ := index.Cursor().Seek(prefix)
	return bytes.HasPrefix(key, prefix)
}

package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"mddb/internal/storage"
)

// Storing a mask, in place of the one with the same key if there is one.
//
// Every set of bits has a name of its own, and the document says which set is
// the mask's. New bits are written beside the old ones; writing the document,
// one transaction, switches to them; then the old ones go. So a mask that is
// being replaced stays readable to the last, and a failure or a crash at any
// step leaves either the old mask or the new one. Bits a crash left without a
// document that names them go with the next write of the mask or with it.

// dicomMaskMu lets one mask be stored at a time: of two requests for the same
// key the later replaces what the earlier stored.
var dicomMaskMu sync.Mutex

// dicomMaskWrite is one mask on its way into the store.
type dicomMaskWrite struct {
	docs   *dicomImport
	series *storage.Doc
	mask   *dicomNewMask
	key    string
}

// put writes the document in the given state, if cond holds.
func (w *dicomMaskWrite) put(state string, cond writeCondition) (storage.Doc, error) {
	meta := w.mask.meta(w.series, state)
	doc, _, err := w.docs.putDocument(w.key, meta, w.mask.text(meta), state == dicomImportComplete, cond)
	return doc, err
}

// storeDicomMask stores a mask of a series and returns its key and the document
// of the series.
func (s *Server) storeDicomMask(ctx context.Context, collection, seriesKey string, n *dicomNewMask) (string, *storage.Doc, error) {
	series, err := s.loadDicomSeriesDoc(ctx, collection, seriesKey)
	if err != nil {
		return "", nil, err
	}
	w := &dicomMaskWrite{docs: s.dicomChildWriter(collection, series), series: series, mask: n, key: dicomMaskKey(series.Key, n.slug)}
	if err := s.writeDicomMask(collection, w); err != nil {
		return "", nil, dicomMaskStoreError(err)
	}
	return w.key, series, nil
}

// dicomChildWriter writes documents that belong to a series, as the import writes
// its own. They live no longer than the series.
func (s *Server) dicomChildWriter(collection string, series *storage.Doc) *dicomImport {
	req := &dicomImportRequest{collection: collection}
	if series.ExpiresAt > 0 {
		req.ttl = max(1, series.ExpiresAt-time.Now().Unix())
	}
	return &dicomImport{s: s, req: req}
}

// replace takes over from the stored mask with the same key that a clinician
// chose it. The result of a model does not replace one a person decided about.
func (n *dicomNewMask) replace(stored *storage.Doc) error {
	old := newDicomMaskInfo(stored)
	if n.modelled != nil && old.decided() {
		return errDicomMaskDecided
	}
	n.currentSince = old.CurrentSince
	return nil
}

// writeDicomMask writes the bits and the document of a mask.
func (s *Server) writeDicomMask(collection string, w *dicomMaskWrite) error {
	dicomMaskMu.Lock()
	defer dicomMaskMu.Unlock()
	stored, err := s.loadDocByRef(collection, w.key, dicomDocumentLang)
	w.mask.bits = newMaskBits()
	isNew := errors.Is(err, errDocNotFound)
	if err == nil {
		err = w.mask.replace(stored)
	}
	if isNew {
		// A mask that is not there yet begins as an unfinished document: what
		// a crash leaves can be seen and deleted.
		var partial storage.Doc
		partial, err = w.put(dicomImportPartial, writeCondition{IfAbsent: true})
		stored = &partial
	}
	if err != nil {
		return err
	}
	revision := docRevision(stored)
	ref := maskRef{collection, stored.ID, w.mask.bits}
	if err = s.writeMask(ref, w.mask.mask); err == nil {
		err = s.writeModelVectors(ref, w.mask.modelled)
	}
	if err == nil {
		_, err = w.put(dicomImportComplete, writeCondition{ExpectedRevision: revision})
	}
	if err != nil && isNew {
		// It goes only if it is still the unfinished one.
		_ = s.deleteDocumentIf(collection, w.key, dicomDocumentLang, revision)
	}
	// Whichever bits the document does not name: the old ones, or the new ones
	// after a failure.
	s.deleteMask(collection, stored.ID)
	if err != nil {
		return err
	}
	return s.dropDicomOrphan(collection, w.series.Key, w.key)
}

// dropDicomOrphan removes a document that was just stored under a series when the
// series was deleted meanwhile, as the import does with pixels: who deleted the images, by the
// study for instance, could not know of it.
func (s *Server) dropDicomOrphan(collection, seriesKey, key string) error {
	if _, err := s.loadDocByRef(collection, seriesKey, dicomDocumentLang); !errors.Is(err, errDocNotFound) {
		return nil
	}
	if err := s.deleteDocumentInternal(collection, key, dicomDocumentLang); err != nil && !errors.Is(err, errDocNotFound) {
		return err
	}
	return errDicomNoSeries
}

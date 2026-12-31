package main

import (
	"context"
	"errors"

	"mddb/internal/storage"
	"mddb/internal/volume"
)

// dicomSeriesImport stores one series of an upload.
type dicomSeriesImport struct {
	im     *dicomImport
	study  *dicomImportStudy
	series *dicomImportSeries
	// key is that of the series document.
	key    string
	result *dicomSeriesResult
	// writeStudy writes the study document when nobody has.
	writeStudy func() error

	plan *dicomVolumePlan
	// facts is what the series document says besides the plan.
	facts dicomSeriesFacts
	// written is the series document as this import wrote it last.
	written *storage.Doc
}

// docID is the ID the pixels are stored under.
func (si *dicomSeriesImport) docID() string {
	return genID(si.im.req.collection, si.key, dicomDocumentLang)
}

// run imports the series. A dicomError refuses this series only. Pixels
// written for a document that was deleted meanwhile are removed.
func (si *dicomSeriesImport) run(ctx context.Context) error {
	err := si.store(ctx)
	if errors.Is(err, errVolumeCorrupt) {
		err = errDicomDamaged
	}
	if err == nil || si.written == nil {
		return err
	}
	if _, loadErr := si.im.s.loadDocByRef(si.im.req.collection, si.key, dicomDocumentLang); errors.Is(loadErr, errDocNotFound) {
		si.im.s.deleteVolume(si.im.req.collection, si.docID())
		si.result.ImportState = ""
		return dicomInvalid("the series was deleted during the import")
	}
	return err
}

func (si *dicomSeriesImport) store(ctx context.Context) error {
	if si.series.frames > dicomMaxSeriesFrames {
		return errDicomTooManySlices
	}
	existing, err := si.existingPixels()
	if err != nil {
		return err
	}
	plan, readable, rest := planDicomSeries(si.series)
	si.plan = plan
	// Before anything is made for every frame: a header may claim any number.
	if plan.frames() > volume.MaxSlices {
		return errDicomTooManySlices
	}
	si.collectFacts(existing)
	if !readable {
		return si.storeMetadata(existing)
	}
	if err := checkDicomSeriesSize(&plan.header, si.facts.sliceCount, si.im.s.Dicom.MaxSeriesBytes); err != nil {
		return err
	}
	for _, image := range rest {
		si.im.fail(image.file, "the pixels were not stored: "+image.obstacle.Error())
	}
	return si.storePixels(ctx, existing)
}

// existingPixels is the manifest of what earlier imports stored, nil for
// nothing. The pixels say themselves whose they are, so that they do not rest on
// the document for it.
func (si *dicomSeriesImport) existingPixels() (*volume.Manifest, error) {
	r, err := si.im.s.openVolume(si.im.req.collection, si.docID())
	if errors.Is(err, errVolumeNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.manifest.SubjectId == si.study.subject {
		return &r.manifest, nil
	}
	if _, err := si.im.s.loadDocByRef(si.im.req.collection, si.key, dicomDocumentLang); !errors.Is(err, errDocNotFound) {
		return nil, errDicomOtherSubject
	}
	// Left behind by a series that is gone: whoever deleted it did it to make
	// room for this import.
	si.im.s.deleteVolume(si.im.req.collection, si.docID())
	return nil, nil
}

// collectFacts sets what is known before the pixels are read. Slices of an
// earlier import that stay count too: one uncalibrated slice makes the series
// uncalibrated, one with text in the picture marks it.
func (si *dicomSeriesImport) collectFacts(existing *volume.Manifest) {
	f := &si.facts
	f.sliceCount = si.plan.frames()
	f.calibrated = si.plan.calibrated
	f.burnedIn = burnedInOf(si.series.images)
	f.recognizable = si.im.recognizableOf(si.series)
	f.coverage = si.plan.geometry.Coverage
	f.issues = dicomGeometryIssues(si.plan.geometry)
	if existing != nil {
		f.recognizable = combineBurnedIn(f.recognizable, volumeRecognizable(existing))
		if kept := si.plan.kept(existing); len(kept) > 0 {
			f.sliceCount += len(kept)
			f.calibrated = f.calibrated && calibratedVolume(&volume.Manifest{Modality: existing.Modality, Slices: kept})
			f.burnedIn = combineBurnedIn(f.burnedIn, slicesBurnedIn(kept))
		}
		return
	}
	// Without pixels nothing tells which images were there before. An error is
	// the first import, or a database that fails the write below too.
	if previous, err := si.im.s.loadDocByRef(si.im.req.collection, si.key, dicomDocumentLang); err == nil {
		f.sliceCount = max(f.sliceCount, derefInt(dicomMeta(previous.Meta).count(dicomMetaSliceCount), 0))
	}
}

// storeMetadata stores a series whose pixels cannot be read.
func (si *dicomSeriesImport) storeMetadata(existing *volume.Manifest) error {
	reason := "the pixels cannot be read: " + si.plan.images[0].obstacle.Error()
	if existing != nil {
		return dicomInvalid("%s; the slices stored before are unchanged", reason)
	}
	si.result.Reason = reason
	return si.writeDocument(dicomImportComplete)
}

// storePixels stores the pixels between the two versions of the document.
func (si *dicomSeriesImport) storePixels(ctx context.Context, existing *volume.Manifest) error {
	// The writer refuses slices that do not match the stored ones before the
	// document changes.
	si.plan.header.SubjectId = si.study.subject
	si.plan.header.Recognizable = statedOrEmpty(si.facts.recognizable)
	si.plan.header.RecognizableDeclared = declaresRecognizable(si.series)
	w, err := si.im.s.newVolumeWriter(si.im.req.collection, si.docID(), si.plan.header)
	if err != nil {
		return refuseDicomMismatch(err)
	}
	si.facts.hasPixels = true
	if err := si.writeDocument(dicomImportPartial); err != nil {
		return err
	}
	if err := si.writeSlices(ctx, w); err != nil {
		return err
	}
	final := existing
	if len(w.manifest.Slices) > 0 {
		m, err := si.finishPixels(ctx, w)
		if err != nil {
			return err
		}
		final = &m
	} else {
		si.result.Reason = "none of the images could be decoded"
	}
	si.facts.measured(final)
	return si.writeDocument(dicomImportComplete)
}

// writeDocument writes the series document, after its study's. The second
// version replaces only the first: a document deleted or changed meanwhile is
// not brought back.
func (si *dicomSeriesImport) writeDocument(state string) error {
	if err := si.writeStudy(); err != nil {
		return err
	}
	si.facts.state = state
	meta := si.im.seriesMeta(si)
	var cond writeCondition
	outdated := false
	if si.written != nil {
		cond.ExpectedRevision = docRevision(si.written)
	} else if previous, err := si.im.s.loadDocByRef(si.im.req.collection, si.key, dicomDocumentLang); err == nil {
		outdated = dicomMeta(previous.Meta).analysedFacts() != meta.analysedFacts()
	}
	var doc storage.Doc
	var isNew bool
	err := si.im.putOwned(si.study, si.key, func() (err error) {
		doc, isNew, err = si.im.putDocument(si.key, meta, dicomSeriesText(meta), state == dicomImportComplete, cond)
		return err
	})
	var conflict *RevisionConflictError
	if errors.As(err, &conflict) {
		return dicomInvalid("the series was changed during the import; import it again")
	}
	if err != nil {
		return err
	}
	if si.written == nil {
		si.facts.isNew = isNew
	}
	if outdated {
		// The slices may be the same, and what was measured with other facts would
		// still be taken for theirs. Now, because a repeated import sees no change.
		si.im.s.deleteAnalysesOf(si.im.req.collection, &doc)
	}
	si.written = &doc
	si.result.ImportState, si.result.SliceCount, si.result.HasPixels = state, si.facts.sliceCount, si.facts.hasPixels
	if state == dicomImportComplete {
		if si.facts.isNew {
			si.im.result.added++
		} else {
			si.im.result.updated++
		}
	}
	return nil
}

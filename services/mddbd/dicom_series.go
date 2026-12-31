package main

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"mddb/internal/storage"
	"mddb/internal/volume"
)

// Reading one stored series: its document, its manifest and its values. The
// image, measure and surface functions start here, so they agree on what a
// readable series is and answer the same way for one that is not.
//
//	openDicomSeries   one look, for a request that reads a single slice
//	readDicomSeries   for a request that reads many slices: notices an import
//	                  that replaced some of them on the way
//
// dicom_series_values.go reads its slices, dicom_series_errors.go holds the
// refusals and dicom_series_part.go the part of it that a request selects.

const (
	// dicomDocumentLang is the language of every document of the module: their
	// text is generated.
	dicomDocumentLang = "en_US"

	// dicomMaxSliceValues bounds one slice, which is held in memory as a
	// whole: 8192×8192, more than any detector has.
	dicomMaxSliceValues = 64 << 20
)

const dicomUnitHU = "HU"

// dicomSeries is a series that can be read. It is not safe for concurrent use.
type dicomSeries struct {
	key, studyDate, modality string
	// calibrated: the rescaled values are HU, as the manifest has it.
	calibrated bool
	manifest   *volume.Manifest

	reader *volumeReader
	values []uint16 // the slice read last
	cells  []byte   // the cut-out handed to package dicom last
}

// loadDicomSeriesDoc loads the document of a series by its key and notes
// its subject for the audit log. It refuses a
// key that names no series with 404; any other failure is errDicomDocumentRead.
func (s *Server) loadDicomSeriesDoc(ctx context.Context, collection, key string) (*storage.Doc, error) {
	doc, err := s.loadDocByRef(collection, key, dicomDocumentLang)
	if errors.Is(err, errDocNotFound) || err == nil && first(doc.Meta[metaKind]) != dicomKindSeries {
		return nil, errDicomNoSeries
	}
	if err != nil {
		return nil, errDicomDocumentRead
	}
	noteDicomSubject(ctx, doc)
	return doc, nil
}

// openDicomSeries finds a series by its key. It refuses an unknown one with
// 404 and one without readable pixels with 409.
func (s *Server) openDicomSeries(ctx context.Context, collection, key string) (*dicomSeries, error) {
	doc, err := s.loadDicomSeriesDoc(ctx, collection, key)
	if err != nil {
		return nil, err
	}
	meta := dicomMeta(doc.Meta)
	if !meta.imported() {
		return nil, errDicomUnfinished
	}
	if !meta.flag(dicomMetaHasPixels) {
		return nil, errDicomNoPixels
	}
	reader, err := s.openVolume(collection, doc.ID)
	if err != nil {
		return nil, dicomSeriesError(err)
	}
	d := &dicomSeries{
		key: doc.Key, studyDate: meta.text(dicomMetaStudyDate), modality: meta.text(dicomMetaModality),
		calibrated: calibratedVolume(&reader.manifest), manifest: &reader.manifest, reader: reader,
	}
	if d.sliceValues() > dicomMaxSliceValues {
		return nil, dicomErrorf(http.StatusConflict, "the slices of this series have more than %d pixels", dicomMaxSliceValues)
	}
	return d, nil
}

// calibratedVolume reports whether the rescaled values of a stored series are
// HU: it is a CT, and every slice defines them so. The calibrated metadata of
// the document is a copy of this that a caller may have changed.
func calibratedVolume(m *volume.Manifest) bool {
	return m.Modality == "CT" && !slices.ContainsFunc(m.Slices, func(s volume.Slice) bool { return !s.Hounsfield })
}

// readDicomSeries opens a series and calls read. When an import changed the
// stored slices before read returned, what it saw may be a mixture: it is
// called once more on the series as it is now, so it must start from nothing.
func (s *Server) readDicomSeries(ctx context.Context, collection, key string, read func(*dicomSeries) error) error {
	err := s.readDicomSeriesOnce(ctx, collection, key, read)
	if errors.Is(err, errVolumeChanged) {
		err = s.readDicomSeriesOnce(ctx, collection, key, read)
	}
	return dicomSeriesError(err)
}

// readDicomSeriesOnce returns errVolumeChanged when the slices are not the
// same after read as before it.
func (s *Server) readDicomSeriesOnce(ctx context.Context, collection, key string, read func(*dicomSeries) error) error {
	series, err := s.openDicomSeries(ctx, collection, key)
	if err != nil {
		return err
	}
	readErr := read(series)
	if err := ctx.Err(); err != nil {
		return err
	}
	after, err := s.openDicomSeries(ctx, collection, key)
	if err != nil {
		return err
	}
	if err := checkSameSlices(series.manifest, after.manifest); err != nil {
		return err
	}
	return readErr
}

// unit is the unit of the rescaled values, empty when they have none.
func (d *dicomSeries) unit() string {
	if d.calibrated {
		return dicomUnitHU
	}
	return ""
}

// sliceValues is the number of values in one slice.
func (d *dicomSeries) sliceValues() int64 {
	return int64(d.manifest.Rows) * int64(d.manifest.Cols)
}

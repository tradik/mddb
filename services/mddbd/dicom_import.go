package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"mddb/internal/volume"
)

// The import of DICOM files (module dicom), part of POST /v1/upload.
//
//	dicom_import_sources.go  the files of the upload, ZIPs included
//	dicom_import_headers.go  first pass: the header of every file
//	dicom_import_inventory.go its result: images grouped by study and series
//	dicom_import_plan.go     which slices of a series are stored, and how
//	dicom_import_series.go   one series: its document, its pixels, its document again
//	dicom_import_pixels.go   second pass: the pixels, one image at a time
//	dicom_import_stats.go    statistics of the stored values
//	dicom_docs.go            metadata and text of the documents
//	dicom_recognizable.go    whether they could show who it is
//	dicom_history.go         earlier versions of the documents
//	dicom_subject.go         whose images they are
//	dicom_upload.go          the request the files arrive with
//
// A series document is written twice: with importState partial before its
// pixels, complete after them. Importing the same files again gives the same
// documents and pixels, and a further part of a series joins it. Neither the
// answer nor the log names a file: entries have numbers.

// dicomImport is one import in progress.
type dicomImport struct {
	s      *Server
	req    *dicomImportRequest
	result *dicomImportResult
	// firstError is the first series that failed.
	firstError error
	// buffer holds the slice being stored, reused for the next one.
	buffer []uint16
}

// fail reports a file that should have been imported.
func (im *dicomImport) fail(file dicomFile, message string) {
	im.result.failed++
	im.note(file, message)
}

// note reports a file that is left out without being a failure.
func (im *dicomImport) note(file dicomFile, message string) {
	if len(im.result.Problems) < dicomMaxProblems {
		im.result.Problems = append(im.result.Problems, dicomImportProblem{File: file.archive, Entry: file.entry, Message: message})
	}
}

// importDicom imports the DICOM parts of an upload, when no more than
// dicomMaxImports run at the same time. An upload of which no
// series could be stored is an error, else the answer says what went wrong. An
// import that started returns its result with the error too, for the audit log.
func (s *Server) importDicom(ctx context.Context, req *dicomImportRequest, parts []dicomPart) (*dicomImportResult, error) {
	if err := s.dicomGuard(); err != nil {
		return nil, err
	}
	if req.subjectID == "" && len(s.Dicom.PseudonymKey) == 0 {
		return nil, errDicomNeedsSubject
	}
	release, err := takeDicomImportSlot()
	if err != nil {
		return nil, err
	}
	defer release()
	im := &dicomImport{s: s, req: req, result: &dicomImportResult{}}
	err = im.run(ctx, parts)
	slog.Info("DICOM import", "stored", im.result.added+im.result.updated, "failed", im.result.failed,
		"problems", len(im.result.Problems), "completed", err == nil)
	return im.result, err
}

func (im *dicomImport) run(ctx context.Context, parts []dicomPart) error {
	sources, err := openDicomParts(parts, im.s.Dicom.MaxUploadBytes)
	defer sources.close()
	if err != nil {
		return err
	}
	inventory, err := im.readDicomHeaders(ctx, sources.files)
	if err != nil {
		return err
	}
	im.result.imported = inventory.studies
	for _, study := range inventory.studies {
		if err := im.importStudy(ctx, study); err != nil {
			return err
		}
	}
	if im.result.added+im.result.updated > 0 {
		return nil
	}
	return im.nothingStored()
}

// nothingStored is the error of an import without a stored series: the first
// reason there is.
func (im *dicomImport) nothingStored() error {
	if im.firstError != nil {
		return im.firstError
	}
	if len(im.result.Problems) > 0 {
		p := im.result.Problems[0]
		return dicomInvalid("no image could be imported; entry %d: %s", p.Entry, p.Message)
	}
	return dicomInvalid("the upload holds no DICOM image")
}

// importStudy imports the series of a study. One that is refused is reported
// and the next one follows; any other error ends the import.
func (im *dicomImport) importStudy(ctx context.Context, study *dicomImportStudy) error {
	result := &dicomStudyResult{Key: dicomStudyKey(study.uid), SubjectID: study.subject}
	im.result.Studies = append(im.result.Studies, result)
	stored, refusal := false, 0
	writeStudy := sync.OnceValue(func() error { return im.putStudy(study) })
	for number, series := range study.series {
		imported := &dicomSeriesImport{im: im, study: study, series: series, writeStudy: writeStudy,
			key: dicomSeriesKey(study.uid, series.uid)}
		imported.result = &dicomSeriesResult{Key: imported.key}
		result.Series = append(result.Series, imported.result)
		err := imported.run(ctx)
		var refused *dicomError
		if err == nil {
			stored = true
			continue
		}
		if !errors.As(err, &refused) || errors.Is(err, errDicomInflated) {
			return dicomStoreFailure(err)
		}
		slog.Warn("DICOM series not imported", "series", number+1, "err", refused)
		imported.result.Error = refused.message
		im.result.failed++
		refusal = cmp.Or(refusal, refused.status)
		if im.firstError == nil {
			im.firstError = refused
		}
	}
	study.status = refusal
	if stored {
		study.status = http.StatusOK
	}
	return nil
}

// dicomStoreFailure keeps the errors a client is told about and replaces any
// other, which may name a document, by its type.
func dicomStoreFailure(err error) error {
	var refused *dicomError
	if errors.As(err, &refused) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		asQuotaError(err) != nil || asReadOnlyError(err) != nil || asTenantLimitError(err) != nil {
		return err
	}
	if errors.Is(err, volume.ErrInvalidManifest) || errors.Is(err, errVolumeIncomplete) {
		return err // these name slice numbers only
	}
	return fmt.Errorf("storing a DICOM series failed (%T)", err)
}

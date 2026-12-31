package main

import (
	"context"
	"errors"
	"io"
	"net/http"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// The first pass of an import: the header of every file, which says what it
// is and whose. It decides what is stored before anything is written. Of each
// header only what a slice needs is kept, in a bounded size.

const (
	// dicomHeaderMaxBytes bounds the header, inflated, of one file.
	dicomHeaderMaxBytes = 16 << 20
	// dicomHeaderMaxInflated bounds the header of a deflated file: a few bytes
	// of it can stand for many, and one upload can hold dicomMaxEntries files.
	dicomHeaderMaxInflated = 1 << 20
	// dicomMaxImagePixels is the largest image, rows times columns, whose
	// pixels are loaded: 50 million. A 24×30 cm mammography plate read at
	// 43.75 µm has 38 million, a 35×129 cm long-length radiograph at 0.1 mm 45
	// million. One image takes twice 2 bytes per pixel while it is stored.
	dicomMaxImagePixels = 48 << 20
	// dicomMaxSeriesFrames is how many frames of one series are looked at.
	// Images that do not fit the volume count here, so it is more than a
	// volume holds.
	dicomMaxSeriesFrames = 2 * volume.MaxSlices
	// dicomMaxHeaderValue bounds one attribute kept of a header.
	dicomMaxHeaderValue = 4 << 10
	// dicomMaxUploadSeries is how many series one upload may hold.
	dicomMaxUploadSeries = 1000
	// dicomMaxAttribute and dicomMaxDescription are how much of a short text
	// attribute and of a description is stored.
	dicomMaxAttribute   = 64
	dicomMaxDescription = 1024
	// dicomModalityOther is the standard's own term for any other modality.
	dicomModalityOther = "OT"
)

// readDicomHeaders sorts the files of an upload into studies and series.
// Files that are not DICOM are counted, DICOM files that cannot be imported
// are reported; only a limit of the whole upload is an error.
func (im *dicomImport) readDicomHeaders(ctx context.Context, files []dicomFile) (*dicomInventory, error) {
	inv := &dicomInventory{byUID: map[string]*dicomImportStudy{}}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		in, err := parseDicomFile(file, dicom.Options{
			Pixels: dicom.StopBeforePixels,
			Limits: dicom.Limits{MaxBytes: dicomHeaderMaxBytes, MaxInflatedBytes: dicomHeaderMaxInflated, MaxValueBytes: dicomMaxHeaderValue},
		})
		switch {
		case errors.Is(err, errDicomInflated):
			return nil, errDicomInflated
		case errors.Is(err, dicom.ErrNotDICOM):
			im.result.Skipped++
			continue
		case err != nil:
			im.fail(file, dicomFileProblem(err))
			continue
		case !in.HasPixelData:
			// An index (DICOMDIR), a report, a presentation state.
			im.note(file, "the file holds no image")
			continue
		}
		subject, err := im.s.dicomSubject(im.req, &in.Identity)
		if err == nil {
			err = inv.add(file, in, subject)
		}
		if errors.Is(err, errDicomTooManySeries) {
			return nil, err
		}
		if err != nil {
			im.fail(file, err.Error())
		}
	}
	return inv, nil
}

var errDicomTooManySeries = dicomErrorf(http.StatusRequestEntityTooLarge, "the upload holds more than %d series", dicomMaxUploadSeries)

// parseDicomFile reads one file of an upload. What a deflated file inflates to
// counts against the budget of the upload, as what a ZIP unpacks to does.
func parseDicomFile(file dicomFile, opts dicom.Options) (*dicom.Instance, error) {
	r, err := file.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	opts.Limits.MaxFramePixels = dicomMaxImagePixels
	if file.left != nil {
		opts.WrapInflated = func(r io.Reader) io.Reader { return &inflatedReader{ReadCloser: io.NopCloser(r), left: file.left} }
	}
	return dicom.Parse(r, opts)
}

// dicomFileProblem says why a file could not be read. The reader's own errors
// name offsets and tags only; any other may name a file, so it is not quoted.
func dicomFileProblem(err error) string {
	for _, known := range []error{
		dicom.ErrMalformed, dicom.ErrLimit, dicom.ErrUnsupportedTransferSyntax,
		dicom.ErrUnsupportedPixelFormat, dicom.ErrPixelData,
	} {
		if errors.Is(err, known) {
			return err.Error()
		}
	}
	return "the file cannot be read"
}

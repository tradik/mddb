package main

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// The second pass of an import: every image is read again, now with its
// pixels, and stored before the next one is opened. One image file, one slice
// and the store's transaction are all that is in memory.

// writeSlices stores the images of the plan. One that cannot be decoded is
// reported and left out.
func (si *dicomSeriesImport) writeSlices(ctx context.Context, w *volumeWriter) error {
	opts := dicom.Options{Pixels: dicom.LoadPixels, Limits: dicom.Limits{MaxBytes: si.im.s.Dicom.MaxUploadBytes}}
	for i, image := range si.plan.images {
		if err := ctx.Err(); err != nil {
			return err
		}
		in, err := parseDicomFile(image.file, opts)
		if err == nil {
			err = in.PixelError()
		}
		if err == nil {
			err = si.writeImage(w, image, in)
		}
		var failed *volumeWriteError
		switch {
		case errors.Is(err, errDicomInflated):
			return errDicomInflated
		case errors.As(err, &failed):
			return failed.err
		case err != nil:
			si.im.fail(image.file, "the pixels were not stored: "+dicomFileProblem(err))
			continue
		}
		// The window to start with is that of a slice in the middle.
		if w.manifest.Window == nil || i == len(si.plan.images)/2 {
			if window, err := in.DefaultWindow(0); err == nil {
				w.manifest.Window = &volume.Window{Center: window.Center, Width: window.Width}
			}
		}
	}
	return nil
}

// volumeWriteError marks a failure to store, as opposed to one to decode.
type volumeWriteError struct{ err error }

func (e *volumeWriteError) Error() string { return e.err.Error() }

// writeImage stores the frames of one loaded image.
func (si *dicomSeriesImport) writeImage(w *volumeWriter, image *dicomImage, in *dicom.Instance) error {
	im := si.im
	for frame := range image.frames {
		// The frame is loaded, so its size is real: allocated once.
		im.buffer = slices.Grow(im.buffer[:0], w.manifest.Rows*w.manifest.Cols)
		err := in.EachBand(frame, w.manifest.BandRows, func(_ int, values []uint16) error {
			im.buffer = append(im.buffer, values...)
			return nil
		})
		if err != nil {
			return err
		}
		if err := w.writeSlice(si.plan.slice(image, frame), im.buffer); err != nil {
			return &volumeWriteError{err}
		}
	}
	return nil
}

// finishPixels writes the manifest and, when they are not known yet, the
// statistics of all stored slices.
func (si *dicomSeriesImport) finishPixels(ctx context.Context, w *volumeWriter) (volume.Manifest, error) {
	m, err := w.finish()
	if err != nil {
		// A mismatch here: another import of the series ended since this began.
		return m, refuseDicomMismatch(err)
	}
	if m.Statistics != nil {
		return m, nil
	}
	if m.Statistics, err = dicomVolumeStatistics(ctx, &volumeReader{s: w.s, ref: w.ref, manifest: m}); err == nil {
		err = w.s.putVolumeStatistics(w.ref.collection, w.ref.docID, m)
	}
	if errors.Is(err, errVolumeChanged) {
		// Another import has finished: it computes the statistics of the
		// slices it left.
		err = nil
	}
	return m, err
}

// refuseDicomMismatch turns the store's refusal to join slices into the
// answer of the import; any other error is returned as it is.
func refuseDicomMismatch(err error) error {
	if errors.Is(err, volume.ErrOtherSubject) {
		return errDicomOtherSubject
	}
	if errors.Is(err, volume.ErrMergeMismatch) || errors.Is(err, volume.ErrInvalidManifest) {
		return dicomErrorf(http.StatusConflict, "the images do not match those stored of this series: %v", err)
	}
	return err
}

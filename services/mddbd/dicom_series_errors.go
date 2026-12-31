package main

import (
	"errors"
	"net/http"
)

// The refusals of a series that cannot be read. A request that names one
// series gets them as they are; a comparison, which reads several, says with
// dicomEntryError which one it means.

var (
	errDicomNoSeries   = dicomErrorf(http.StatusNotFound, "no such series")
	errDicomUnfinished = dicomErrorf(http.StatusConflict, "the import of this series is not finished")
	errDicomNoPixels   = dicomErrorf(http.StatusConflict, "this series has no stored pixels")
	errDicomImporting  = dicomErrorf(http.StatusConflict, "an import is changing this series: try again")
	// errDicomDamaged: importing over it would keep what is damaged elsewhere.
	errDicomDamaged = dicomErrorf(http.StatusInternalServerError,
		"the stored pixels of this series are damaged: delete the series and import it again")
	// errDicomDocumentRead stands for the cause, whose text may hold the
	// document's ID and with it UIDs.
	errDicomDocumentRead = errors.New("the document of a series could not be read")
)

// dicomSeriesError turns an error of the volume store into the refusal a
// client gets. Any other error is returned as it is.
func dicomSeriesError(err error) error {
	switch {
	case errors.Is(err, errVolumeCorrupt):
		return errDicomDamaged
	case errors.Is(err, errVolumeNotFound):
		return errDicomNoPixels
	case errors.Is(err, errVolumeIncomplete):
		return dicomErrorf(http.StatusConflict, "the stored pixels of this series are incomplete: import it again")
	case errors.Is(err, errVolumeSliceRange):
		return dicomInvalid("the series has no slice with this index")
	case errors.Is(err, errVolumeChanged):
		return errDicomImporting
	}
	return err
}

// dicomPixelError is dicomSeriesError for one entry of a comparison. It is
// kept apart because its answers differ: pixels that are missing and pixels
// that are incomplete get one text, and a slice out of range is no fault of
// the request, whose regions were checked, so it stays an internal error.
func dicomPixelError(entry string, err error) error {
	switch {
	case errors.Is(err, errVolumeNotFound), errors.Is(err, errVolumeIncomplete):
		return dicomNoPixels(entry)
	case errors.Is(err, errVolumeChanged), errors.Is(err, errVolumeCorrupt):
		return dicomEntryError(entry, dicomSeriesError(err))
	}
	return err
}

func dicomNoPixels(entry string) error {
	return dicomErrorf(http.StatusConflict, "%s: the pixels of this series are not stored, or not completely", entry)
}

// dicomEntryError puts the entry of the request that a refusal is about in
// front of it. Any other error is returned as it is.
func dicomEntryError(entry string, err error) error {
	var refused *dicomError
	if errors.As(err, &refused) {
		return dicomErrorf(refused.status, "%s: %s", entry, refused.message)
	}
	return err
}

package main

// The DICOM part of an upload's answer. It names no file: entries have numbers.

// dicomMaxProblems is how many problems an answer lists.
const dicomMaxProblems = 100

// dicomImportResult is the DICOM part of an upload's answer.
type dicomImportResult struct {
	Studies []*dicomStudyResult `json:"studies,omitempty"`
	// Problems lists the files that were left out, the first dicomMaxProblems.
	Problems []dicomImportProblem `json:"problems,omitempty"`
	// Skipped counts the ZIP entries that are not DICOM.
	Skipped int `json:"skipped,omitempty"`

	// added, updated and failed go into the counts of the whole upload.
	added, updated, failed int
	// imported are the studies found in the upload, for the audit log.
	imported []*dicomImportStudy
}

// dicomStudyResult is a study the upload held images of.
type dicomStudyResult struct {
	Key       string               `json:"key"`
	SubjectID string               `json:"subjectId"`
	Series    []*dicomSeriesResult `json:"series"`
}

// dicomSeriesResult is a series as it is stored after the upload.
type dicomSeriesResult struct {
	Key string `json:"key"`
	// SliceCount is the total, those of earlier uploads included.
	SliceCount int `json:"sliceCount"`
	// ImportState is empty when nothing was stored.
	ImportState string `json:"importState,omitempty"`
	HasPixels   bool   `json:"hasPixels"`
	// Reason is why a series has no pixels.
	Reason string `json:"reason,omitempty"`
	// Error is why the import of the series failed.
	Error string `json:"error,omitempty"`
}

// dicomImportProblem is a file that was left out. Entry counts from 1: among
// the uploaded files or, with File, in the ZIP that is uploaded file File.
type dicomImportProblem struct {
	File    int    `json:"file,omitempty"`
	Entry   int    `json:"entry"`
	Message string `json:"message"`
}

package main

import "mddb/internal/segmenter"

// What clients see of a job of the segmentation model (dicom_segmenter_jobs.go).

// The states of a job, and those of a series in it.
const (
	dicomJobRunning   = "running"
	dicomJobDone      = "done"
	dicomJobFailed    = "failed"
	dicomJobCancelled = "cancelled"

	dicomSeriesWaiting = "waiting"
	dicomSeriesSending = "sending"
	dicomSeriesQueued  = segmenter.StateQueued  // at the service
	dicomSeriesRunning = segmenter.StateRunning // at the service
	dicomSeriesStoring = "storing"
	dicomSeriesSkipped = "skipped"
)

// dicomSegmenterJobState is a job as clients see it.
type dicomSegmenterJobState struct {
	ID         string `json:"id"`
	Collection string `json:"collection"`
	// Study is set for a job on a whole study.
	Study      string                 `json:"study,omitempty"`
	State      string                 `json:"state"`
	StartedAt  string                 `json:"startedAt"`
	FinishedAt string                 `json:"finishedAt,omitempty"`
	Series     []dicomSegmenterSeries `json:"series"`
}

// dicomSegmenterSeries is a series of a job.
type dicomSegmenterSeries struct {
	Key   string `json:"key"`
	State string `json:"state"`
	// Progress is 0 to 1, absent while the service does not say.
	Progress *float64 `json:"progress,omitempty"`
	// Reason and Message say why a series was skipped or failed.
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Model made the result.
	Model *segmenter.Model `json:"model,omitempty"`
	// VectorDimension is the length of the vectors kept with the masks, 0 for none.
	VectorDimension int `json:"vectorDimension,omitempty"`
	// Masks are the stored ones, NotStored the other structures of the result.
	Masks     []dicomSegmenterMask    `json:"masks"`
	NotStored []dicomSegmenterProblem `json:"notStored"`
}

// dicomSegmenterMask is a mask a job stored.
type dicomSegmenterMask struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Structure is the organ, or model: and the name the model gave.
	Structure  string   `json:"structure"`
	Organ      string   `json:"organ,omitempty"`
	VoxelCount int64    `json:"voxelCount"`
	VolumeMm3  *float64 `json:"volumeMm3,omitempty"`
	Confidence *float64 `json:"confidence,omitempty"`
	Incomplete bool     `json:"incomplete,omitempty"`
}

// dicomSegmenterProblem is a structure of the result without a new mask.
type dicomSegmenterProblem struct {
	Name string `json:"name"`
	// Reason is empty, leftOut or decided.
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

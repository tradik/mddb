package main

import (
	"context"
	"net/http"

	"mddb/internal/imgcompare"
	"mddb/internal/volume"
)

// POST /v1/dicom/measure and the dicom_measure tool: statistics of the values
// of one series, or of a part of it.

// dicomMeasureRequest names a series and, optionally, the part to measure.
type dicomMeasureRequest struct {
	Collection string      `json:"collection"`
	Key        string      `json:"key"`
	Slices     *dicomRange `json:"slices,omitempty"`
	Box        *dicomBox   `json:"box,omitempty"`
	// Intervals hold min <= value < max. Empty means
	// imgcompare.DefaultIntervals, whose last one includes its max, for a
	// calibrated series and none for any other.
	Intervals []imgcompare.Interval `json:"intervals,omitempty"`
}

// dicomMeasureResponse is what was measured, and in which part.
type dicomMeasureResponse struct {
	Key       string `json:"key"`
	StudyDate string `json:"studyDate"`
	Modality  string `json:"modality"`
	// Unit is HU for a calibrated series, else empty: such values cannot be
	// compared with those of another image.
	Unit       string `json:"unit"`
	Calibrated bool   `json:"calibrated"`
	// Slices and Box are the part that was measured, always in full.
	Slices dicomRange `json:"slices"`
	Box    dicomBox   `json:"box"`
	// Voxels counts the values measured. Pixels the source marks as padding
	// are left out of it and counted in Padding.
	Voxels  int64 `json:"voxels"`
	Padding int64 `json:"padding"`
	// VoxelVolumeMm3 is absent when the size of a voxel is not known, as for
	// an X-ray image.
	VoxelVolumeMm3 *float64 `json:"voxelVolumeMm3,omitempty"`
	// Statistics is absent when no value was measured.
	Statistics *dicomStatistics       `json:"statistics,omitempty"`
	Intervals  []dicomIntervalMeasure `json:"intervals"`
	// GeometryIssues are the codes stored with the series. With a sliceGap the
	// volumes are lower bounds.
	GeometryIssues []string `json:"geometryIssues"`
}

// dicomStatistics describes the measured values.
type dicomStatistics struct {
	volume.Statistics

	Percentiles dicomPercentiles `json:"percentiles"`
}

// dicomPercentiles are read from the histogram, so they are exact to one bin.
type dicomPercentiles struct {
	P1  float64 `json:"p1"`
	P5  float64 `json:"p5"`
	P25 float64 `json:"p25"`
	P50 float64 `json:"p50"`
	P75 float64 `json:"p75"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
}

// dicomIntervalMeasure is the count of one interval.
type dicomIntervalMeasure struct {
	imgcompare.Interval

	Voxels int64 `json:"voxels"`
	// Fraction is Voxels over the voxels measured, 0 when there are none.
	Fraction  float64  `json:"fraction"`
	VolumeMm3 *float64 `json:"volumeMm3,omitempty"`
}

func (q *dicomMeasureRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	if err := q.Slices.check("slices", volume.MaxSlices); err != nil {
		return err
	}
	if err := q.Box.check("box"); err != nil {
		return err
	}
	return checkDicomIntervals(q.Intervals)
}

func (s *Server) handleDicomMeasure(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomMeasureRequest, *dicomMeasureResponse]{
		method: http.MethodPost, decode: decodeDicomMeasure, run: s.dicomMeasure, write: writeDicomJSON[*dicomMeasureResponse],
	})
}

func decodeDicomMeasure(r *http.Request) (*dicomMeasureRequest, error) {
	req := &dicomMeasureRequest{}
	return req, decodeDicomBody(r, req)
}

// dicomMeasure measures the part of the series a validated request selects.
func (s *Server) dicomMeasure(_ context.Context, _ *dicomMeasureRequest) (*dicomMeasureResponse, error) {
	return nil, errDicomNotImplemented
}

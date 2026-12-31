package main

import (
	"cmp"
	"context"
	"math"
	"net/http"

	"mddb/internal/dicom"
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
	// Mask is the key of a mask of the series: only its voxels are measured, of
	// the part when one is given.
	Mask string `json:"mask,omitempty"`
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
	// Mask is the mask the values were measured inside; absent without one.
	Mask *dicomUsedMask `json:"mask,omitempty"`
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
	if err := checkDicomMaskKey(q.Mask); err != nil {
		return err
	}
	return checkDicomIntervals(q.Intervals)
}

func (s *Server) handleDicomMeasure(w http.ResponseWriter, r *http.Request) {
	// A large series can take longer than the server's write timeout. The work
	// ends with the request's context when the client goes away.
	liftWriteDeadline(w, r)
	serveDicom(s, w, r, dicomEndpoint[*dicomMeasureRequest, *dicomMeasureResponse]{
		method: http.MethodPost, decode: decodeDicomMeasure, run: s.dicomMeasure, write: writeDicomJSON[*dicomMeasureResponse],
	})
}

func decodeDicomMeasure(r *http.Request) (*dicomMeasureRequest, error) {
	req := &dicomMeasureRequest{}
	return req, decodeDicomBody(r, req)
}

// dicomMeasure measures the part of the series a validated request selects.
func (s *Server) dicomMeasure(ctx context.Context, req *dicomMeasureRequest) (*dicomMeasureResponse, error) {
	mask, err := s.seriesMask(ctx, req.Collection, req.Key, req.Mask)
	if err != nil {
		return nil, err
	}
	var resp *dicomMeasureResponse
	err = s.readDicomSeries(ctx, req.Collection, req.Key, func(series *dicomSeries) (err error) {
		resp, err = series.measure(ctx, req, mask)
		return err
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// measure answers req from the series, inside mask unless that is nil.
func (d *dicomSeries) measure(ctx context.Context, req *dicomMeasureRequest, mask *dicomMask) (*dicomMeasureResponse, error) {
	part, err := newDicomSeriesPart(d.manifest, req.Slices, req.Box)
	if err = cmp.Or(err, mask.fits(d.manifest)); err != nil {
		return nil, err
	}
	part.mask = mask.bits()
	if err := d.checkWork(part.readSlices()); err != nil {
		return nil, err
	}
	intervals, closed := d.measureIntervals(req.Intervals)
	bins, summary, err := d.summarize(ctx, part, closed)
	if err != nil {
		return nil, err
	}
	resp := &dicomMeasureResponse{
		Key: d.key, StudyDate: d.studyDate, Modality: d.modality, Unit: d.unit(), Calibrated: d.calibrated,
		Slices: part.slices, Box: dicomBox{Rows: &part.rows, Columns: &part.columns}, Mask: mask.used(d.manifest),
		Voxels: summary.Count, Padding: summary.Padding, VoxelVolumeMm3: dicomVoxelVolume(d.manifest),
		Statistics: bins.statistics(summary), Intervals: make([]dicomIntervalMeasure, len(intervals)),
		GeometryIssues: append([]string{}, d.manifest.GeometryIssues...),
	}
	for i, interval := range intervals {
		n := summary.InIntervals[i]
		measured := dicomIntervalMeasure{Interval: interval, Voxels: n, Fraction: float64(n) / float64(max(1, summary.Count))}
		if resp.VoxelVolumeMm3 != nil {
			measured.VolumeMm3 = new(float64(n) * *resp.VoxelVolumeMm3)
		}
		resp.Intervals[i] = measured
	}
	return resp, nil
}

// summarize counts the values of the part.
func (d *dicomSeries) summarize(ctx context.Context, part dicomSeriesPart, intervals []dicom.Interval) (dicomBins, dicom.Summary, error) {
	bins := d.measureBins(part.slices)
	summarizer, err := dicom.NewSummarizer(dicom.SummaryOptions{
		Bins: dicomFineBins, HistogramRange: bins.span(), Intervals: intervals,
	}, dicom.Measure{})
	if err != nil || !bins.usable() {
		return bins, dicom.Summary{}, dicomErrorf(http.StatusConflict, "the rescale of this series gives no usable values")
	}
	summary, err := d.summarizePart(ctx, summarizer, part)
	return bins, summary, err
}

// measureIntervals returns the intervals to count, and the same ones for
// package dicom, which counts both ends: there the upper end is the last
// number below max. Only the last default interval includes its max.
//
// newDicomCountRanges does the opposite for a comparison: its own counting is
// min <= value < max, as in imgcompare, so there the last default max is moved
// up instead.
func (d *dicomSeries) measureIntervals(asked []imgcompare.Interval) ([]imgcompare.Interval, []dicom.Interval) {
	defaults := len(asked) == 0 && d.calibrated
	if defaults {
		asked = imgcompare.DefaultIntervals()
	}
	closed := make([]dicom.Interval, len(asked))
	for i, v := range asked {
		closed[i] = dicom.Interval{Low: v.Min, High: math.Nextafter(v.Max, math.Inf(-1))}
	}
	if defaults {
		closed[len(closed)-1].High = asked[len(asked)-1].Max
	}
	return asked, closed
}

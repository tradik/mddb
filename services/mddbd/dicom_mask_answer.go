package main

import (
	"context"
	"math"
	"slices"

	"mddb/internal/segment"
	"mddb/internal/volume"
)

// Measuring a mask, and the answer that describes it after it was stored.

// dicomMaskAnswer describes a mask that was just stored.
type dicomMaskAnswer struct {
	Collection string `json:"collection"`
	// Key is the mask's own key, SeriesKey that of the series it belongs to.
	Key       string `json:"key"`
	SeriesKey string `json:"seriesKey"`
	StudyDate string `json:"studyDate"`
	Label     string `json:"label"`
	// Method is regionGrow or imported.
	Method     string `json:"method"`
	VoxelCount int64  `json:"voxelCount"`
	// VolumeMm3 is absent when the size of a voxel is not known.
	VolumeMm3 *float64 `json:"volumeMm3,omitempty"`
	MeanHu    float64  `json:"meanHu"`
	SdHu      float64  `json:"sdHu"`
	MinHu     int      `json:"minHu"`
	MaxHu     int      `json:"maxHu"`
	// Bounds is the smallest box around the mask.
	Bounds dicomIndexBox `json:"bounds"`
	// Report says how the region was grown; absent for an imported mask.
	Report       *segment.Report `json:"report,omitempty"`
	ReviewStatus string          `json:"reviewStatus"`
	Caveats      []string        `json:"caveats"`
}

// dicomIndexBox is a part of a volume.
type dicomIndexBox struct {
	Slices  dicomRange `json:"slices"`
	Rows    dicomRange `json:"rows"`
	Columns dicomRange `json:"columns"`
}

const (
	dicomCaveatGrown = "The region was grown from the given seeds by value alone. The server does not recognise organs: " +
		"the label is the caller's, and the region may leave out parts of the structure or include its neighbours."
	dicomCaveatImported = "The mask was made outside the server, which cannot check what it shows or whether its slices " +
		"were in the order of the series."
	dicomCaveatCandidate = "It is a candidate for review by a person."
	dicomCaveatGaps      = "Slices are missing in the series, so the volume is a lower bound."
)

// storedDicomMask stores a measured mask and describes it.
func (s *Server) storedDicomMask(ctx context.Context, collection, seriesKey string, n *dicomNewMask) (*dicomMaskAnswer, error) {
	key, series, err := s.storeDicomMask(ctx, collection, seriesKey, n)
	if err != nil {
		return nil, err
	}
	bounds, _ := n.mask.Bounds() // a stored mask has voxels
	made := dicomCaveatImported
	if n.report != nil {
		made = dicomCaveatGrown
	}
	answer := &dicomMaskAnswer{
		Collection: collection, Key: key, SeriesKey: series.Key, StudyDate: first(series.Meta[dicomMetaStudyDate]),
		Label: n.label, Method: n.method, VoxelCount: n.stats.Voxels, VolumeMm3: n.stats.VolumeMm3,
		MeanHu: n.stats.Mean, SdHu: n.stats.StdDev, MinHu: n.stats.Min, MaxHu: n.stats.Max,
		Bounds: dicomIndexBox{dicomRange(bounds.Slices), dicomRange(bounds.Rows), dicomRange(bounds.Columns)},
		Report: n.report, ReviewStatus: dicomReviewCandidate, Caveats: []string{made, dicomCaveatCandidate},
	}
	if n.gaps && n.stats.VolumeMm3 != nil {
		answer.Caveats = append(answer.Caveats, dicomCaveatGaps)
	}
	return answer, nil
}

// checkHU refuses a series whose values are not Hounsfield units.
func (d *dicomSeries) checkHU() error {
	if !d.calibrated {
		return errDicomNotCalibrated
	}
	return nil
}

// measureMask fills in what the series says about the voxels of the mask.
func (d *dicomSeries) measureMask(ctx context.Context, n *dicomNewMask) (err error) {
	reader, _ := d.maskReader()
	n.stats, err = segment.Measure(ctx, n.mask, reader, dicomMaskSpacing(d.manifest))
	n.digest = dicomSeriesDigest(d.manifest)
	n.gaps = slices.Contains(d.manifest.GeometryIssues, volume.IssueSliceGap)
	return err
}

// maskReader delivers the HU values of the series, and the value that pixels
// marked as padding have in them, nil when the source marks none. The work is
// bounded by what an import stores: each slice is read a few times.
func (d *dicomSeries) maskReader() (*dicomSliceReader, *int16) {
	r := &dicomSliceReader{series: d, budget: math.MaxInt64}
	m := d.manifest
	if m.PaddingValue == nil {
		return r, nil
	}
	pattern := uint16(*m.PaddingValue & math.MaxUint16) // #nosec G115 -- masked; checked below
	if dicomStoredValue(pattern, m.Signed) != float64(*m.PaddingValue) {
		return r, nil // no pixel can have this value
	}
	r.rescale(m.Slices[0].RescaleSlope, m.Slices[0].RescaleIntercept)
	r.padding = new(r.table[pattern])
	return r, r.padding
}

// dicomMaskSpacing is the size of a voxel, nil when dicomVoxelVolume does not
// know it.
func dicomMaskSpacing(m *volume.Manifest) *segment.Spacing {
	if dicomVoxelVolume(m) == nil {
		return nil
	}
	return &segment.Spacing{Slice: m.SliceSpacing, Row: m.PixelSpacing.Row, Column: m.PixelSpacing.Col}
}

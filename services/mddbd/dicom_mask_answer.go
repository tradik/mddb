package main

import (
	"context"
	"math"
	"slices"

	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/segmenter"
	"mddb/internal/storage"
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
	// Method is regionGrow, denseFocus, imported, or spineAnalysis, aortaAnalysis or
	// bodyAnalysis.
	Method     string `json:"method"`
	VoxelCount int64  `json:"voxelCount"`
	// VolumeMm3 is absent when the size of a voxel is not known.
	VolumeMm3 *float64 `json:"volumeMm3,omitempty"`
	// Uncertainty is that of volumeMm3, meanHu and, for a focus, maxDiameterMm.
	Uncertainty dicomErrors `json:"uncertainty,omitempty"`
	MeanHu      float64     `json:"meanHu"`
	SdHu        float64     `json:"sdHu"`
	MinHu       int         `json:"minHu"`
	MaxHu       int         `json:"maxHu"`
	// Bounds is the smallest box around the mask.
	Bounds dicomIndexBox `json:"bounds"`
	// SizeMm is the extent along the columns, rows and slices; absent when the
	// size of a voxel is not known.
	SizeMm []float64 `json:"sizeMm,omitempty"`
	// Focus says what the server measured on a dense focus; absent for other
	// masks.
	Focus *dicomMaskFocus `json:"focus,omitempty"`
	// Report says how the region was grown; absent for an imported mask.
	Report *segment.Report `json:"report,omitempty"`
	// The rest says how the server found an organ; absent for other masks.
	Organ   string `json:"organ,omitempty"`
	Located string `json:"located,omitempty"`
	// Confidence is 0 to 1.
	Confidence *float64 `json:"confidence,omitempty"`
	// Incomplete: the scan ends inside the organ.
	Incomplete bool           `json:"incomplete,omitempty"`
	Seeds      []dicomSeed    `json:"seeds,omitempty"`
	Checks     []locate.Check `json:"checks,omitempty"`
	// Source is builtin, segmenter, seeds or imported. Model and Structure are set
	// for segmenter.
	Source    string           `json:"source"`
	Model     *segmenter.Model `json:"model,omitempty"`
	Structure string           `json:"structure,omitempty"`
	// Fallback says why the server found the organ itself although the request
	// prefers the model.
	Fallback     *dicomFallback `json:"fallback,omitempty"`
	ReviewStatus string         `json:"reviewStatus"`
	Caveats      []string       `json:"caveats"`
}

// dicomIndexBox is a part of a volume.
type dicomIndexBox struct {
	Slices  dicomRange `json:"slices"`
	Rows    dicomRange `json:"rows"`
	Columns dicomRange `json:"columns"`
}

const (
	dicomCaveatGrown = "The region was grown from the given seeds by value alone. The label is " +
		"the caller's, and the region may leave out parts of the structure or include its neighbours."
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
	return n.describe(collection, key, series), nil
}

// describe is the answer about a measured mask that is stored under key.
func (n *dicomNewMask) describe(collection, key string, series *storage.Doc) *dicomMaskAnswer {
	bounds, _ := n.mask.Bounds() // a stored mask has voxels
	made := dicomCaveatImported
	switch {
	case n.modelled != nil:
		made = dicomCaveatSegmenter
	case n.focus != nil:
		made = dicomCaveatFocusMask
	case n.located != nil:
		made = dicomCaveatLocated
	case n.report != nil:
		made = dicomCaveatGrown
	}
	answer := &dicomMaskAnswer{
		Collection: collection, Key: key, SeriesKey: series.Key, StudyDate: first(series.Meta[dicomMetaStudyDate]),
		Label: n.label, Method: n.method, VoxelCount: n.stats.Voxels, VolumeMm3: n.stats.VolumeMm3,
		MeanHu: n.stats.Mean, SdHu: n.stats.StdDev, MinHu: n.stats.Min, MaxHu: n.stats.Max,
		Bounds:      dicomIndexBox{dicomRange(bounds.Slices), dicomRange(bounds.Rows), dicomRange(bounds.Columns)},
		Uncertainty: n.errors.answer(), SizeMm: n.sizeMm, Focus: n.focus, Report: n.report, ReviewStatus: dicomReviewCandidate, Caveats: []string{made, dicomCaveatCandidate},
		Source: dicomMaskSource(n.method, n.located != nil),
	}
	if n.focus != nil {
		answer.Caveats = append(answer.Caveats, dicomCaveatSuggestion)
	}
	if n.gaps && n.stats.VolumeMm3 != nil {
		answer.Caveats = append(answer.Caveats, dicomCaveatGaps)
	}
	if n.located != nil {
		n.located.answer(answer, n.seeds)
	}
	if n.modelled != nil {
		n.modelled.answer(answer)
	}
	return answer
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
	if n.stats, err = segment.Measure(ctx, n.mask, reader, dicomMaskSpacing(d.manifest)); err != nil {
		return err
	}
	if spacing := dicomMaskSpacing(d.manifest); spacing != nil {
		b, _ := n.mask.Bounds()
		extent := func(r segment.Range, mm float64) float64 { return roundTo(float64(r.End-r.Start)*mm, 1) }
		n.sizeMm = []float64{extent(b.Columns, spacing.Column), extent(b.Rows, spacing.Row), extent(b.Slices, spacing.Slice)}
	}
	n.digest = dicomSeriesDigest(d.manifest)
	n.gaps = slices.Contains(d.manifest.GeometryIssues, volume.IssueSliceGap)
	return d.measureErrors(ctx, n)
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

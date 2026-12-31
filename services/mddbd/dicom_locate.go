package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"mddb/internal/locate"
	"mddb/internal/segment"
)

// POST /v1/dicom/segment with organ: the server finds the seed and the values
// itself (package locate), and grows, measures and stores the region as for
// seeds of a caller.

const (
	// dicomLocatedAutomatically is the value of located in a mask the server
	// found by itself.
	dicomLocatedAutomatically = "automatic"
	// dicomReasonNotCT is the refusal of a series without HU; the others are
	// those of package locate.
	dicomReasonNotCT = "notCT"

	dicomCaveatLocated = "The server found the organ by its usual place, size, shape and density. The outline can leave out a part of it " +
		"or include tissue beside it."
	dicomCaveatIncomplete = "The scan ends inside the organ, so the volume is a lower bound."
)

// dicomOrganLabels are the labels of masks without one from the caller.
var dicomOrganLabels = map[locate.Organ]string{
	locate.Liver: "Liver", locate.Spleen: "Spleen", locate.LeftKidney: "Left kidney", locate.RightKidney: "Right kidney",
	locate.Gallbladder: "Gallbladder", locate.Stomach: "Stomach", locate.Pancreas: "Pancreas, body and tail", locate.UrinaryBladder: "Urinary bladder",
	locate.LeftPsoas: "Left psoas muscle", locate.RightPsoas: "Right psoas muscle", locate.LeftLung: "Left lung", locate.RightLung: "Right lung",
	locate.LeftRibs: "Left ribs", locate.RightRibs: "Right ribs", locate.LeftHipBone: "Left hip bone", locate.RightHipBone: "Right hip bone",
	locate.Sacrum: "Sacrum", locate.LeftFemoralHead: "Left femoral head", locate.RightFemoralHead: "Right femoral head",
}

// dicomLocated says how the server found an organ; part of the metadata of the
// mask.
type dicomLocated struct {
	organ      string
	confidence float64
	incomplete bool
	checks     []locate.Check
}

// checkOrgan checks a request that names an organ: nothing else may say what to
// grow.
func (q *dicomSegmentRequest) checkOrgan() error {
	label, known := dicomOrganLabels[locate.Organ(q.Organ)]
	if !known {
		return dicomInvalid("organ must be one of %v", locate.Organs())
	}
	if q.growsByValue() {
		return dicomInvalid("with organ the server finds the region itself: leave out seeds, values and limits")
	}
	if q.Label == "" {
		q.Label = label
	}
	return nil
}

// growsByValue reports whether the request says itself what to grow.
func (q *dicomSegmentRequest) growsByValue() bool {
	return len(q.Seeds) > 0 || q.HuMin != nil || q.HuMax != nil || q.Tolerance != nil || q.Slices != nil || q.Box != nil ||
		q.OpeningRadius != 0 || q.MaxVoxels != 0
}

// locate finds an organ, extracts and measures it. It reserves the memory it
// needs first.
func (d *dicomSeries) locate(ctx context.Context, req *dicomSegmentRequest, memory *dicomMemory) (*dicomNewMask, error) {
	if !d.calibrated {
		return nil, d.organRefusal(req, dicomReasonNotCT, "the values of this series are not calibrated")
	}
	series, err := d.locateSeries()
	if err != nil {
		return nil, d.organRefusal(req, locate.ReasonGeometry, "an organ is found only in one evenly spaced stack of axial slices")
	}
	if err := memory.reserve(ctx, d.locateBytes(series.Spacing), errDicomSegmentTooLarge); err != nil {
		return nil, err
	}
	series.Sacrum = req.sacrum
	if req.search == nil {
		req.search = &dicomOrganSearch{}
	}
	found, err := req.search.find(ctx, series, dicomSeriesDigest(d.manifest), locate.Organ(req.Organ))
	if err != nil {
		return nil, dicomLocateError(req.Organ, err)
	}
	mask, report, err := segment.Grow(ctx, series.Dims, found.Reader, segment.Options{
		Seeds: found.Seeds, Min: found.Min, Max: found.Max, Within: found.Within,
		MaxBorderFraction: 1, // the package has judged how much of it lies on the end of the scan
	})
	if err != nil {
		return nil, dicomGrowError(err, report)
	}
	n := &dicomNewMask{
		label: req.Label, slug: req.slug, method: dicomMaskGrown, mask: mask, report: &report, seeds: dicomSeeds(found.Seeds),
		located: &dicomLocated{organ: req.Organ, confidence: found.Confidence, incomplete: found.CutOff, checks: found.Checks},
	}
	return n, d.measureMask(ctx, n)
}

// locateSeries describes the series to package locate; the error says that it
// is no regular axial stack.
func (d *dicomSeries) locateSeries() (locate.Series, error) {
	step, err := d.sliceStep()
	if err != nil {
		return locate.Series{}, err
	}
	reader, _ := d.maskReader()
	m, g := d.manifest, d.manifest.Geometry
	return locate.Series{
		Dims: dicomDims(m), Spacing: segment.Spacing{Slice: step, Row: m.PixelSpacing.Row, Column: m.PixelSpacing.Col},
		RowDirection: g.RowDirection, ColumnDirection: g.ColDirection, SliceDirection: g.SliceNormal, Reader: reader,
	}, nil
}

// dicomAveragedSlices is how many slices the reader of package locate holds at
// most, over which it averages.
const dicomAveragedSlices = 8

// locateBytes is the memory that finding and extracting an organ takes: the
// region, the voxels it may have, the averaged slices and the grid of the
// search.
func (d *dicomSeries) locateBytes(spacing segment.Spacing) int64 {
	dims := dicomDims(d.manifest)
	return d.growBytes(dicomRange{End: dims.Slices}, 0) + segment.MaskBytes(dims) + 2*dicomAveragedSlices*d.sliceValues() +
		locate.GridBytes(dims, spacing)
}

func dicomSeeds(voxels []segment.Voxel) []dicomSeed {
	seeds := make([]dicomSeed, len(voxels))
	for i, v := range voxels {
		seeds[i] = dicomSeed(v)
	}
	return seeds
}

// organRefusal says why an organ cannot be searched in the series.
func (*dicomSeries) organRefusal(req *dicomSegmentRequest, reason, message string) error {
	return dicomLocateError(req.Organ, &locate.Refusal{Reason: reason, Message: message})
}

// dicomLocateError turns a refusal of package locate into an answer. Any other
// error is returned as it is.
func dicomLocateError(organ string, err error) error {
	var refusal *locate.Refusal
	if !errors.As(err, &refusal) {
		return err
	}
	detail := map[string]any{"reason": refusal.Reason, "organ": organ}
	if len(refusal.Checks) > 0 {
		detail["confidence"], detail["checks"] = refusal.Confidence, refusal.Checks
	}
	return &dicomError{status: http.StatusConflict, message: "the organ was not found: " + refusal.Message, detail: detail}
}

// meta adds what the mask document says about how the organ was found.
func (l *dicomLocated) meta(m dicomMeta) {
	m.set(dicomMetaOrgan, l.organ)
	m.set(dicomMetaLocated, dicomLocatedAutomatically)
	m.set(dicomMetaConfidence, dicomNumber(l.confidence))
	if l.incomplete {
		m.set(dicomMetaIncomplete, strconv.FormatBool(true))
	}
}

// answer adds the same to the answer of the request.
func (l *dicomLocated) answer(a *dicomMaskAnswer, seeds []dicomSeed) {
	a.Organ, a.Located, a.Confidence, a.Incomplete = l.organ, dicomLocatedAutomatically, &l.confidence, l.incomplete
	a.Checks, a.Seeds = l.checks, slices.Clone(seeds)
	if caveat := dicomOrganCaveats[locate.Organ(l.organ)]; caveat != "" {
		a.Caveats = append(a.Caveats, caveat)
	}
	if l.incomplete {
		a.Caveats = append(a.Caveats, dicomCaveatIncomplete)
	}
}

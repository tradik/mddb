package main

import (
	"context"
	"errors"
	"math"
	"net/http"

	"mddb/internal/register"
	"mddb/internal/review"
)

// POST /v1/dicom/segment with focus: a dense focus that a review lists is
// stored as a mask of its own. It knows the mask of the organ it lies in, by
// which it is placed when dates are compared (dicom_register.go).

const (
	dicomCaveatFocusMask = "The mask holds the voxels of a dense focus above the middle between its density and that of the organ. " +
		"The size of a focus of a few voxels is uncertain by about one voxel on every side."
	// dicomFocusPickMm is how far from the given place the centre of a focus
	// may lie.
	dicomFocusPickMm = 5
)

// dicomFocusRequest names a focus of a review.
type dicomFocusRequest struct {
	// Mask is the mask that was reviewed, Centre the centre of the focus, or
	// any voxel near it.
	Mask   string     `json:"mask"`
	Centre *dicomSeed `json:"centre"`
	// The rest as in the review.
	Organ          string   `json:"organ,omitempty"`
	DenseMinHu     *float64 `json:"denseMinHu,omitempty"`
	DenseMinVoxels *int     `json:"denseMinVoxels,omitempty"`
}

// dicomMaskFocus is what a mask says about the focus it holds.
type dicomMaskFocus struct {
	// ParentMask is the mask of the organ.
	ParentMask string `json:"parentMask"`
	// CentreMm is in the axes of the patient.
	CentreMm      register.Vec    `json:"centreMm"`
	MaxDiameterMm float64         `json:"maxDiameterMm"`
	MaxHu         float64         `json:"maxHu"`
	CoreHu        float64         `json:"coreHu"`
	Position      dicomFocusPlace `json:"position"`
	Suggestion    string          `json:"suggestion"`
	// Confidence is that of the suggestion.
	Confidence float64 `json:"confidence"`
}

func (f *dicomMaskFocus) meta(m dicomMeta) {
	m.set(dicomMetaParentMask, f.ParentMask)
	m.setNumbers(dicomMetaCentreMm, f.CentreMm[:])
	m.setNumber(dicomMetaMaxDiameterMm, &f.MaxDiameterMm)
	m.setNumber(dicomMetaMaxHu, &f.MaxHu)
	m.setNumber(dicomMetaCoreHu, &f.CoreHu)
	m.set(dicomMetaFocusRegion, f.Position.Region)
	m.set(dicomMetaFocusThird, f.Position.Third)
	m.set(dicomMetaSuggestion, f.Suggestion)
	m.setNumber(dicomMetaConfidence, &f.Confidence)
}

func newDicomMaskFocus(m dicomMeta) *dicomMaskFocus {
	number := func(key string) float64 { return derefFloat64(m.number(key), 0) }
	f := &dicomMaskFocus{
		ParentMask: m.text(dicomMetaParentMask), MaxDiameterMm: number(dicomMetaMaxDiameterMm), MaxHu: number(dicomMetaMaxHu),
		CoreHu: number(dicomMetaCoreHu), Position: dicomFocusPlace{m.text(dicomMetaFocusRegion), m.text(dicomMetaFocusThird)},
		Suggestion: m.text(dicomMetaSuggestion), Confidence: number(dicomMetaConfidence),
	}
	copy(f.CentreMm[:], m.numbers(dicomMetaCentreMm, 3))
	return f
}

// checkFocus checks a request that names a focus: nothing else may say what to
// extract.
func (q *dicomSegmentRequest) checkFocus() (err error) {
	f := q.Focus
	if q.Organ != "" || q.growsByValue() {
		return dicomInvalid("with focus the server knows the region: leave out organ, seeds, values and limits")
	}
	if err := checkDicomText("focus.mask", f.Mask, dicomMaxMaskKeyLength, true); err != nil {
		return err
	}
	if f.Centre == nil {
		return dicomInvalid("missing focus.centre")
	}
	if err := checkReviewOrgan(f.Organ); err != nil {
		return err
	}
	if err := checkDenseLimits(&f.DenseMinHu, &f.DenseMinVoxels); err != nil {
		return err
	}
	if q.Label != "" { // without one the server makes it
		q.Label, q.slug, err = dicomMaskNames(q.Label, q.Name)
	}
	return err
}

// extractFocus finds the focus again, by the rules of the review, and measures
// it as a mask.
func (s *Server) extractFocus(ctx context.Context, req *dicomSegmentRequest, memory *dicomMemory) (*dicomNewMask, error) {
	parent, err := s.seriesMask(ctx, req.Collection, req.Key, req.Focus.Mask)
	if err != nil {
		return nil, err
	}
	kind := dicomReviewKind(dicomOrganOf(req.Focus.Organ, &parent.dicomMaskInfo))
	if kind == review.Other {
		return nil, dicomInvalid("dense foci are looked for in a kidney or a gallbladder: say with focus.organ if the mask shows one")
	}
	n := &dicomNewMask{label: req.Label, slug: req.slug, method: dicomMaskOfFocus}
	err = s.readDicomSeries(ctx, req.Collection, req.Key, func(d *dicomSeries) error {
		align, err := s.alignDicomMask(ctx, d, parent, req.Collection, "", memory)
		if err != nil {
			return err
		}
		structure, err := d.reviewStructure(ctx, kind, align, parent, memory)
		if err != nil {
			return err
		}
		if err := n.takeFocus(ctx, structure, req.Focus, align.own); err != nil {
			return err
		}
		return d.measureMask(ctx, n)
	})
	if err != nil {
		return nil, err
	}
	memory.release()
	if n.label == "" {
		if n.label, err = s.focusLabel(ctx, req.Collection, &parent.dicomMaskInfo, n.focus.CentreMm); err != nil {
			return nil, err
		}
		n.label, n.slug, err = dicomMaskNames(n.label, req.Name)
	}
	return n, err
}

// takeFocus makes the focus a request names the mask.
func (n *dicomNewMask) takeFocus(ctx context.Context, structure *review.Structure, q *dicomFocusRequest, frame *register.Frame) error {
	foci, err := structure.DenseFoci(ctx, *q.DenseMinHu, *q.DenseMinVoxels)
	if err != nil {
		return err
	}
	f, err := pickDicomFocus(&foci, frame, q.Centre)
	if err != nil {
		return err
	}
	n.focus = &dicomMaskFocus{
		ParentMask: q.Mask, CentreMm: dicomPoint(f.CentreMm), MaxDiameterMm: f.MaxDiameterMm, MaxHu: f.MaxHU, CoreHu: f.CoreHU,
		Position: dicomFocusPlace{f.Position.Region, f.Position.Third}, Suggestion: f.Kind, Confidence: f.Confidence,
	}
	n.errors.volumeMm3, n.errors.maxDiameterMm = f.Errors.VolumeMm3, f.Errors.MaxDiameterMm
	n.mask, err = structure.Mask(f)
	return err
}

// pickDicomFocus is the focus whose centre is next to a voxel.
func pickDicomFocus(foci *review.Foci, frame *register.Frame, at *dicomSeed) (*review.DenseFocus, error) {
	if foci.Contrast != "" {
		return nil, &dicomError{status: http.StatusConflict, message: "dense foci cannot be told here: " + foci.Contrast, detail: map[string]any{"reason": "contrast"}}
	}
	place := frame.Place(float64(at.Slice), float64(at.Row), float64(at.Column))
	var best *review.DenseFocus
	nearest := math.Inf(1)
	for i := range foci.List {
		if mm := register.Distance(place, foci.List[i].CentreMm); mm < nearest {
			nearest, best = mm, &foci.List[i]
		}
	}
	if best == nil || nearest > max(dicomFocusPickMm, best.MaxDiameterMm/2) {
		return nil, dicomReasonError(http.StatusConflict, "notFound", "there is no dense focus at this place")
	}
	return best, nil
}

// refusedForGood reports whether an error is a refusal that a later try
// would get again: the data are such, not the load of the server.
func refusedForGood(err error) (*dicomError, bool) {
	var refused *dicomError
	return refused, errors.As(err, &refused) && refused.retryAfter == 0
}

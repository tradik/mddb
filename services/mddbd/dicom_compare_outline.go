package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"mddb/internal/imgcompare"
	"mddb/internal/register"
)

// The outlines in a comparison of masks: each is laid on that of the baseline
// (dicom_register.go), which tells where the structure grew or shrank.

// dicomMaxOutlines is how many of the latest masks are laid on the baseline,
// about a second of work each.
const dicomMaxOutlines = 12

const (
	dicomCaveatOutlines = "For the outlines each mask was moved and turned as a whole onto that of the baseline. Where the status is " +
		"unreliable, they do not match, and no places of a change are given."
	dicomCaveatNoOutline  = "The outline of %s was not compared with the baseline: %s."
	dicomCaveatOldOutline = "Only the outlines of the latest %d masks were compared with the baseline."
)

// compareOutlines adds the outlines to the points of a comparison of masks and
// returns what limits them. A point whose values are left out, for the
// technique of its scan, still has an outline.
func (s *Server) compareOutlines(ctx context.Context, collection string, d *dicomSelection, points []imgcompare.Point) ([]string, error) {
	of := func(key string) *dicomCompared {
		return d.series[slices.IndexFunc(d.series, func(c *dicomCompared) bool { return c.point.Key == key })]
	}
	at := slices.IndexFunc(points, func(p imgcompare.Point) bool { return p.Baseline })
	if at < 0 || !of(points[at].SeriesKey).hasMask() {
		return nil, nil
	}
	baseline := of(points[at].SeriesKey).mask()
	points[at].Focus = comparedFocus(baseline, baseline, nil)
	var caveats []string
	compared := 0
	for i := range slices.Backward(points) {
		c := of(points[i].SeriesKey)
		if i == at || !c.hasMask() {
			continue
		}
		points[i].Focus = comparedFocus(c.mask(), baseline, nil)
		if compared == dicomMaxOutlines {
			caveats = append(caveats, fmt.Sprintf(dicomCaveatOldOutline, dicomMaxOutlines))
			break
		}
		align, err := s.alignStoredMask(ctx, collection, c.mask().Key, baseline.Key)
		var refused *dicomError
		if errors.As(err, &refused) && refused.detail["reason"] != nil {
			caveats = append(caveats, fmt.Sprintf(dicomCaveatNoOutline, fmt.Sprintf("points[%d]", i), refused.message))
			continue
		}
		if err != nil {
			return nil, dicomEntryError(c.entry, err)
		}
		points[i].Registration, points[i].Outline = &align.report, align.outline
		points[i].Focus = comparedFocus(c.mask(), baseline, align)
		compared++
	}
	if compared > 0 {
		caveats = append(caveats, dicomCaveatOutlines)
	}
	return caveats, nil
}

// comparedFocus describes the focus a mask holds, nil for any other mask. Its
// place needs the alignment, except at the baseline.
func comparedFocus(mask, baseline *dicomMaskInfo, align *dicomAlignment) *imgcompare.Focus {
	f := mask.Focus
	if f == nil {
		return nil
	}
	out := &imgcompare.Focus{SizeMm: mask.SizeMm, MaxDiameterMm: f.MaxDiameterMm, MaxHu: f.MaxHu, CoreHu: f.CoreHu}
	errs := dicomErrors{"maxDiameterMm": mask.Errors.maxDiameterMm}
	if mask == baseline {
		out.CentreMm = &f.CentreMm
	}
	if align != nil && align.report.Status != register.StatusUnreliable {
		out.CentreMm = new(dicomPoint(align.toReference.Apply(f.CentreMm)))
		if baseline.Focus != nil {
			out.DisplacementMm = new(roundTo(register.Distance(*out.CentreMm, baseline.Focus.CentreMm), 1))
			errs["displacementMm"] = displacementError(align.own, align.frame, align.report.P95Mm)
			out.Beyond = errs.beyond(map[string]float64{"displacementMm": *out.DisplacementMm})
		}
	}
	out.Uncertainty = errs.known()
	return out
}

// alignStoredMask loads a mask and lays it on the reference.
func (s *Server) alignStoredMask(ctx context.Context, collection, maskKey, reference string) (*dicomAlignment, error) {
	mask, err := s.loadDicomMask(ctx, collection, maskKey)
	if err != nil {
		return nil, err
	}
	series, err := s.openDicomSeries(ctx, collection, mask.SeriesKey)
	if err != nil {
		return nil, err
	}
	memory := &dicomMemory{}
	defer memory.release()
	return s.alignDicomMask(ctx, series, mask, collection, reference, memory)
}

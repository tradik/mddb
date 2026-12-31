package aorta

import (
	"context"

	"mddb/internal/segment"
)

// analysis is what the parts of Analyse share.
type analysis struct {
	series Series
	opts   Options
	affine
	survey *survey
	field  *field
	vessel *vessel
	tube   *tube
	zones  zones
	split  *split
}

// Analyse finds the aorta in a CT series and measures it. The error is a
// *Refusal when the series does not allow reliable measurements, wraps
// ErrOptions for options out of range, and is that of ctx after a cancellation.
func Analyse(ctx context.Context, series Series, opts Options) (*Aorta, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	a := &analysis{series: series, opts: opts}
	if a.affine, err = check(series, opts); err != nil {
		return nil, err
	}
	if err := a.locate(ctx); err != nil {
		return nil, err
	}
	if err := a.vessel.look(ctx, a.field); err != nil {
		return nil, err
	}
	if err := a.usable(); err != nil {
		return nil, err
	}
	pixel := series.Spacing.Row * series.Spacing.Column
	if a.tube, err = a.vessel.fill(ctx, a.field, series.Dims, pixel*series.Spacing.Slice, pixel); err != nil {
		return nil, err
	}
	return a.result(), nil
}

const (
	minSideVoxels = 16
	surveyBytes   = 12        // of a cell: its value, sum and count, or its value and the way of the column
	workBytes     = 128 << 20 // cross-sections and masks
)

// Bytes is about the memory Analyse needs at most for a series, without the
// voxels Reader holds itself. Much less is usual: only the part around the
// vessel is read.
func Bytes(series Series) int64 {
	voxels, cells := surveySize(series)
	return int64(cells*surveyBytes+2.25*voxels) + workBytes // the masks take a bit each
}

// surveySize is the number of voxels of a series and of cells of its survey.
func surveySize(series Series) (voxels, cells float64) {
	a, err := newAffine(series)
	if err != nil {
		return 0, 0 // refused before anything is read
	}
	var s survey
	s.layout(series, a)
	d := series.Dims
	return float64(d.Slices) * float64(d.Rows) * float64(d.Columns), float64(s.n[0]) * float64(s.n[1]) * float64(s.n[2])
}

// check refuses a series that cannot be measured before anything is read.
func check(s Series, opts Options) (affine, error) {
	if s.Modality != "CT" {
		return affine{}, refuse(ReasonNotCT, "the series is not a CT")
	}
	if s.Dims.Slices < minSideVoxels || s.Dims.Rows < minSideVoxels || s.Dims.Columns < minSideVoxels ||
		max(s.Dims.Slices, s.Dims.Rows, s.Dims.Columns) > segment.MaxDimension {
		return affine{}, refuse(ReasonGeometry, "the series is too small along one axis")
	}
	a, err := newAffine(s)
	if err != nil {
		return a, err
	}
	const rounding = 0.01
	if worst := max(s.Spacing.Slice, s.SliceThicknessMm); worst > opts.MaxSliceMm+rounding {
		return a, refuse(ReasonThickSlices, "slices of %.1f mm are too thick for the wall of a vessel; the limit is %.1f mm", worst, opts.MaxSliceMm)
	}
	return a, nil
}

// locate finds the line of the vessel and its outline in the cross-sections.
func (a *analysis) locate(ctx context.Context) error {
	var err error
	if a.survey, err = newSurvey(ctx, a.series, a.affine); err != nil {
		return err
	}
	circles, heights, err := a.survey.track(ctx)
	if err != nil {
		return err
	}
	line := a.survey.lineOf(circles, heights)
	top := a.highest(a.series.Dims)
	above := top-line[0].at[2] > archLook
	reach := a.reach(line)
	if above {
		archBox(reach, &a.affine, line[0].at, top)
	}
	box := reach.box(a.series.Dims)
	if bytes := 2*boxVoxels(box) + workBytes; bytes > a.opts.MaxBytes {
		return refuseSize(bytes, a.opts.MaxBytes)
	}
	if a.field, err = readField(ctx, a.series, a.affine, box); err != nil {
		return err
	}
	if above {
		line = a.field.upstream(line, a.survey.soft)
	}
	if a.vessel, err = a.field.refine(ctx, line, a.survey.soft); err != nil {
		return err
	}
	if a.split, err = a.findSplit(ctx); err != nil {
		return err
	}
	a.vessel.trim()
	return nil
}

// endClear is the least part of the outline that shows at an end of the vessel.
const endClear = 0.3

// trim takes off the ends the scan does not show completely, and those where
// the line has left the vessel.
func (v *vessel) trim() {
	lost := func(s *section) bool { return !s.whole || s.clear() < endClear }
	for len(v.sections) > 0 && lost(&v.sections[0]) {
		v.sections = v.sections[1:]
	}
	for len(v.sections) > 0 && lost(&v.sections[len(v.sections)-1]) {
		v.sections = v.sections[:len(v.sections)-1]
	}
}

const (
	// leastClear is the part of the length that needs a clear boundary, and
	// mostMetal the part that may have metal.
	leastClear, mostMetal = 0.4, 0.5
	// leastMm is the shortest vessel that is measured.
	leastMm = 40
)

// usable refuses a vessel that is too short or does not show well enough.
func (a *analysis) usable() error {
	n := float64(len(a.vessel.sections))
	if n*sectionMm < leastMm {
		return refuse(ReasonNotInView, "the scan shows less than %d mm of a tube like the aorta", leastMm)
	}
	metal, clear := 0.0, 0.0
	for i := range a.vessel.sections {
		s := &a.vessel.sections[i]
		if s.metal {
			metal++
		}
		if s.seen() {
			clear++
		}
	}
	if metal > mostMetal*n {
		return refuse(ReasonMetal, "there is metal in or beside the vessel along %.0f %% of its length", 100*metal/n)
	}
	if clear < leastClear*n {
		return refuse(ReasonUnclear, "the edge of the vessel shows along %.0f %% of its length only", 100*clear/n)
	}
	return nil
}

// seen: the wall shows on enough of the circumference.
func (s *section) seen() bool { return s.whole && s.clear() >= clearEnough }

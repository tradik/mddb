package spine

import (
	"context"
	"errors"
	"math"

	"mddb/internal/segment"
)

// analysis is what the parts of Analyse share.
type analysis struct {
	series Series
	opts   Options
	affine
	survey *survey
	field  *field
	column *column
	levels *levels
	names  names
	metal  []Vec
}

// Analyse finds the vertebral column in a CT series and measures it. The error
// is a *Refusal when the series does not allow reliable measurements, wraps
// ErrOptions for options out of range, and is that of ctx after a cancellation.
func Analyse(ctx context.Context, series Series, opts Options) (*Spine, error) {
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
	return a.measure(ctx)
}

const (
	minSideVoxels = 16
	surveyBytes   = 18       // of a cell: its value, sum and count, and the search for the path
	workBytes     = 64 << 20 // patches, scores, frames, surfaces and masks
)

// Bytes is about the memory Analyse needs at most for a series, without the
// voxels Reader holds itself. Much less is usual: only the part around the
// column is read.
func Bytes(series Series) int64 {
	voxels, cells := surveySize(series)
	return int64(cells*surveyBytes+2*voxels) + workBytes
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
	worst := a.alongColumn(s)
	const rounding = 0.01
	if worst > opts.MaxSliceMm+rounding {
		return a, refuse(ReasonThickSlices, "slices of %.1f mm are too thick to place endplates; the limit is %.1f mm", worst, opts.MaxSliceMm)
	}
	return a, nil
}

// locate finds the column and separates its levels.
func (a *analysis) locate(ctx context.Context) error {
	var err error
	if a.survey, err = newSurvey(ctx, a.series, a.affine); err != nil {
		return err
	}
	path := a.survey.boxPath()
	a.metal = a.survey.metal(path)
	err = a.locateAlong(ctx, path)
	var refusal *Refusal
	if errors.As(err, &refusal) && refusal.Reason != ReasonTooLarge && metalPart(a.metal, path) >= metalLayers {
		return refuse(ReasonMetal, "metal beside the column hides it")
	}
	return err
}

// columnMinMm is the shortest column with MinVertebrae complete bodies.
const columnMinMm = 60

func (a *analysis) locateAlong(ctx context.Context, path []Vec) error {
	box := cropAround(a.affine, a.series.Dims, path)
	if bytes := 2*boxVoxels(box) + workBytes; bytes > a.opts.MaxBytes {
		return refuseSize(bytes, a.opts.MaxBytes)
	}
	var err error
	if a.field, err = readField(ctx, a.series, a.affine, box); err != nil {
		return err
	}
	canal, err := a.field.canal(ctx, path, a.survey.soft, a.survey.bone)
	if err != nil {
		return err
	}
	if len(canal)*stepMm < columnMinMm {
		return refuse(ReasonNoSpine, "no vertebral column is found in the scan")
	}
	if a.column, err = a.field.findColumn(ctx, canal, a.survey.bone); err != nil {
		return err
	}
	if a.levels, err = a.field.findLevels(ctx, a.column, a.survey.bone); err != nil {
		return err
	}
	a.names = a.levels.name(a.field, a.survey, a.column)
	if n := a.levels.complete(); n < MinVertebrae {
		return refuse(ReasonTooFewVertebrae, "the scan shows %d complete vertebral bodies, and at least %d are needed", n, MinVertebrae)
	}
	return nil
}

// measure fills in the result.
func (a *analysis) measure(ctx context.Context) (*Spine, error) {
	s := &Spine{
		LabelsCertain: a.names.certain(), LabelBasis: a.names.basis,
		SoftTissueHu: a.survey.soft, BoneHu: a.survey.bone, SliceMm: rounded(a.field.slice, 2), Options: a.opts,
	}
	bodies, err := a.vertebrae(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range bodies {
		if v != nil {
			s.Vertebrae = append(s.Vertebrae, *v)
		}
	}
	withMetal := 0
	for _, v := range s.Vertebrae {
		if v.Metal {
			withMetal++
		}
	}
	if float64(withMetal) > metalLevels*float64(len(s.Vertebrae)) {
		return nil, refuse(ReasonMetal, "there is metal at %d of %d levels", withMetal, len(s.Vertebrae))
	}
	a.spaces(s)
	a.curves(s)
	a.line(s)
	compareNeighbours(s)
	s.LevelsToReview = a.review(s)
	s.Confidence = confidenceOf(s, len(a.levels.bodies))
	s.Warnings = a.warnings(s, withMetal)
	return s, nil
}

// lineEvery is the distance in mm of the points of the centreline in the answer.
const lineEvery = 5

// line gives the centreline from the first disc to the last.
func (a *analysis) line(s *Spine) {
	first, last := a.levels.discs[0].frame.origin, a.levels.discs[len(a.levels.discs)-1].frame.origin
	for i := 0; i < len(a.column.frames); i += lineEvery / lineMm {
		if p := a.column.frames[i].origin; p[2] <= first[2]+lineEvery && p[2] >= last[2]-lineEvery {
			s.Centreline = append(s.Centreline, a.at(p))
		}
	}
}

// at gives a place in both coordinates.
func (a *analysis) at(p Vec) Place {
	v := a.voxel(p)
	return Place{
		Voxel: segment.Point{Slice: rounded(v.Slice, 1), Row: rounded(v.Row, 1), Column: rounded(v.Column, 1)},
		Mm:    Vec{rounded(p[0], 1), rounded(p[1], 1), rounded(p[2], 1)},
	}
}

func rounded(v float64, digits int) float64 {
	f := math.Pow10(digits)
	return math.Round(v*f)/f + 0 // no negative zero
}

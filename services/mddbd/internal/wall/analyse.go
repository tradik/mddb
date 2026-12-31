package wall

import (
	"context"
	"fmt"
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// sourceSlices is the error from the distance or thickness of the slices.
const sourceSlices = "sliceSpacing"

// thinSliceMm is up to which slice a small opening is shown in several slices.
const thinSliceMm = 3.0

// analysis is what the parts of Analyse share.
type analysis struct {
	*trunk.Planes
	opts  Options
	tones tones
	lung  []bool
	bone  *pelvis
	base  *baseline
	sheet *sheet
	navel struct {
		x, z  int
		found bool
	}
	// voxelMm is the size of a voxel across the patient, and sliceMm the larger
	// of the distance and the thickness of what the scan resolves along it.
	voxelMm, sliceMm float64
	wall             *Wall
}

const (
	// windowBytes is about the memory in which one place is looked at, and voxel
	// masks of the places come on top.
	windowBytes = 96 << 20
	masksKept   = 4
	// leastHeightMm is the least height of the abdomen that can be looked at.
	leastHeightMm = 40
)

// Bytes is about the memory Analyse needs at most for a series, without the
// voxels Reader holds itself. For a series that is no volume it is 0.
func Bytes(series Series) int64 {
	g, err := trunk.NewGeometry(series)
	if err != nil {
		return 0
	}
	low, high := g.Ends()
	return planeBytes(g, series) + sheetBytes(high[2]-low[2], max(rowMm, along(g, series)))
}

// planeBytes is Bytes without the sheet, whose height is that of the abdomen and
// known only when the landmarks are found.
func planeBytes(g *trunk.Geometry, series Series) int64 {
	low, high := g.Ends()
	step := max(rowMm, along(g, series))
	slab := low
	slab[2] += slabMm + 2*step
	slab[0], slab[1] = high[0], high[1]
	return trunk.PlanesBytes(g, trunk.Everything) +
		trunk.FieldBytes(g, g.Box(low, slab)) + windowBytes + masksKept*segment.MaskBytes(series.Dims)
}

// along is the resolution from the head to the feet.
func along(g *trunk.Geometry, s Series) float64 {
	return max(math.Abs(g.Steps[0][2]), math.Abs(g.Steps[1][2]), math.Abs(g.Steps[2][2]), s.SliceThicknessMm*math.Abs(s.SliceDirection[2]))
}

// Analyse follows the muscles and fascia around the abdomen in a CT series and
// lists the places where contents of the abdomen may lie beyond them. The error
// is a *Refusal when the series does not allow it, wraps ErrOptions for options
// out of range, and is that of ctx after a cancellation.
func Analyse(ctx context.Context, series Series, opts Options) (*Wall, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	g, err := trunk.NewGeometry(series)
	if err != nil {
		return nil, err
	}
	a := &analysis{opts: opts, sliceMm: along(g, series)}
	const rounding = 0.01
	if a.sliceMm > opts.MaxSliceMm+rounding {
		return nil, trunk.Refuse(ReasonThickSlices, "slices of %.1f mm are too thick to follow the wall; the limit is %.1f mm", a.sliceMm, opts.MaxSliceMm)
	}
	if need := planeBytes(g, series); need > opts.MaxBytes {
		return nil, trunk.RefuseSize(Bytes(series), opts.MaxBytes)
	}
	for _, step := range g.Steps {
		a.voxelMm = max(a.voxelMm, math.Hypot(step[0], step[1]))
	}
	if a.Planes, err = trunk.NewPlanes(ctx, series, g, trunk.Everything); err != nil {
		return nil, fmt.Errorf("wall: %w", err)
	}
	if err := a.prepare(ctx, series); err != nil {
		return nil, err
	}
	if err := a.measure(ctx); err != nil {
		return nil, err
	}
	return a.wall, nil
}

// prepare finds the landmarks and the layer.
func (a *analysis) prepare(ctx context.Context, series Series) error {
	any := false
	for _, in := range a.Body {
		any = any || in
	}
	if !any {
		return trunk.Refuse(ReasonNoBody, "the scan shows no trunk")
	}
	var ok bool
	if a.tones, ok = newTones(a.Planes); !ok {
		return trunk.Refuse(ReasonNoLayer, "fat and muscle cannot be told apart in the scan")
	}
	a.lung = lungsOf(a.Planes)
	a.bone, _ = findPelvis(a.Planes, a.tones)
	var err error
	if a.base, err = newBaseline(ctx, a.Planes, a.tones); err != nil {
		return err
	}
	low, high := a.heights()
	if high-low < leastHeightMm {
		return trunk.Refuse(ReasonNoBody, "the scan shows less than %d mm of the abdomen", leastHeightMm)
	}
	need := planeBytes(a.Geometry, series) + sheetBytes(high-low, max(rowMm, a.sliceMm))
	if need > a.opts.MaxBytes {
		return trunk.RefuseSize(need, a.opts.MaxBytes)
	}
	if a.sheet, err = a.base.newSheet(ctx, series, low, high, a.sliceMm); err != nil {
		return err
	}
	if err := a.sheet.findEdge(ctx, a.tones); err != nil {
		return err
	}
	a.sheet.skip(a.lung, a.bone)
	return nil
}

// heights are those of the abdomen: from the pubic bones, or the lowest plane
// with the trunk in one part, to the chest.
func (a *analysis) heights() (low, high float64) {
	low, high = math.Inf(1), math.Inf(-1)
	top := chest(a.Planes, a.lung)
	for z, valid := range a.base.valid {
		at := a.Height(z)
		if !valid || z >= top || a.bone != nil && at < a.bone.top {
			continue
		}
		low, high = min(low, at), max(high, at)
	}
	// The outer planes of the survey may lie a little beyond the voxels.
	first, last := a.Ends()
	half := max(rowMm, a.sliceMm) / 2
	return max(low, first[2]+half), min(high, last[2]-half)
}

// measure fills in the result.
func (a *analysis) measure(ctx context.Context) error {
	s := a.sheet
	a.wall = &Wall{
		PlacesToReview: []PlaceToReview{}, UnclearPlaces: []UnclearPlace{}, StomaLike: []Place{}, Levels: []Level{}, Warnings: []string{}, Limits: limits(),
		FatHu: a.tones.fat, MuscleHu: a.tones.muscle, SliceMm: round1(a.sliceMm), Options: a.opts,
		FromZMm: round1(s.low), ToZMm: round1(s.height(s.grid.NZ - 1)),
	}
	w := a.wall
	w.AssessedShare, w.NotAssessed = s.notAssessed()
	w.SubcutaneousMm = s.subcutaneous()
	if a.opts.Spine != nil && a.opts.Spine.LabelsCertain {
		for i := range a.opts.Spine.Vertebrae {
			v := &a.opts.Spine.Vertebrae[i]
			w.Levels = append(w.Levels, Level{Label: v.Label, ZMm: v.Centre.Mm[2]})
		}
	}
	a.umbilicus()
	if err := a.openings(ctx); err != nil {
		return err
	}
	a.xiphoid()
	a.measureMidline()
	groin, sides, err := a.base.groins(ctx, a.bone, a.tones, a.voxelMm)
	if err != nil {
		return err
	}
	w.Groin = groin
	a.groinPlaces(&w.Groin, sides)
	a.hiatus()
	w.Contour = s.contour()
	if slices.ContainsFunc(w.Contour, func(r Ring) bool { return r.Slice == nil }) {
		w.ContourSliceReason = reasonRingCut
	}
	a.warn()
	return ctx.Err()
}

// level is the name of the vertebra at a height, empty when it is not known.
func (a *analysis) level(z float64) string {
	const reach = 25 // mm from the middle of a vertebra to beyond its disc
	name, best := "", float64(reach)
	for _, l := range a.wall.Levels {
		if off := math.Abs(l.ZMm - z); off <= best {
			name, best = l.Label, off
		}
	}
	return name
}

package bowel

import (
	"context"
	"fmt"
	"math"

	"mddb/internal/bodycomp/trunk"
)

const (
	// leastHeightMm is the least height of the abdomen that can be looked at.
	leastHeightMm = 60
	// mostMetal and mostCut are the parts of the cross-sections with metal, and with
	// a cavity beyond the scanned field, that are too much.
	mostMetal, mostCut = 0.4, 0.5
	// workBytes is the memory for profiles, lists and one segment.
	workBytes = 64 << 20
)

// analysis is what the parts of Analyse share.
type analysis struct {
	*scene
	in        *Input
	opts      Options
	traced    []*traced
	levels    []surface
	loose     []pocket
	unclear   []pocket
	pouches   []pouch
	around    [][]surrounding
	elsewhere surrounding
	// owner is the ID of the segment of every cell, 0 for none.
	owner []int16
	// cutShare is the part of the cross-sections with a cavity beyond the scanned
	// field, metalShare that with metal, and unclearDense contrast agent that may
	// lie in vessels.
	cutShare, metalShare, unclearDense float64
	lungSeen                           bool
	out                                *Bowel
}

// Bytes is about the memory Analyse needs at most for a series, without the
// voxels Reader holds itself. For a series that is no volume it is 0.
func Bytes(series Series) int64 {
	g, err := trunk.NewGeometry(series)
	if err != nil {
		return 0
	}
	low, high := g.Ends()
	return trunk.PlanesBytes(g, trunk.Everything) + sceneBytes(g, low, high) + workBytes
}

// Analyse looks at the bowel in a CT series. The error is a *Refusal when the
// series does not allow it, wraps ErrOptions for options out of range, and is
// that of ctx after a cancellation.
func Analyse(ctx context.Context, in Input, opts Options) (*Bowel, error) {
	a := &analysis{in: &in}
	var err error
	if a.opts, err = opts.resolve(); err != nil {
		return nil, err
	}
	if err := a.prepare(ctx); err != nil {
		return nil, err
	}
	if err := a.search(ctx); err != nil {
		return nil, err
	}
	a.report()
	a.review()
	a.warn()
	return a.out, ctx.Err()
}

// prepare checks the series, finds the abdomen and reads it.
func (a *analysis) prepare(ctx context.Context) error {
	s := a.in.Series
	g, err := trunk.NewGeometry(s)
	if err != nil {
		return err
	}
	for _, m := range a.in.organs() {
		if m != nil && m.Dims() != s.Dims {
			return fmt.Errorf("%w: a mask of an organ belongs to a series of another size", ErrOptions)
		}
	}
	sliceMm := max(trunk.Length(g.Steps[0]), s.SliceThicknessMm)
	const rounding = 0.01
	if sliceMm > a.opts.MaxSliceMm+rounding {
		return trunk.Refuse(ReasonThickSlices, "slices of %.1f mm are too thick to follow the bowel; the limit is %.1f mm", sliceMm, a.opts.MaxSliceMm)
	}
	p, err := trunk.NewPlanes(ctx, s, g, trunk.Everything)
	if err != nil {
		return fmt.Errorf("bowel: %w", err)
	}
	r, t, err := a.abdomen(p)
	if err != nil {
		return err
	}
	low, high := r.corners()
	// The whole scan would need more than the trunk in it does.
	if need := trunk.PlanesBytes(g, trunk.Everything) + sceneBytes(g, low, high) + workBytes; need > a.opts.MaxBytes {
		return trunk.RefuseSize(need, a.opts.MaxBytes)
	}
	if a.scene, err = newScene(ctx, s, r, t); err != nil {
		return err
	}
	a.sliceMm = sliceMm
	for _, step := range g.Steps {
		a.voxelMm = max(a.voxelMm, math.Hypot(step[0], step[1]))
	}
	a.down, a.gravityBasis = gravity(g, a.in.PatientPosition)
	a.divide = divideOf(r, a.in.Spine, a.in.Wall)
	a.column = newColumn(r, a.in.Spine)
	return nil
}

// search finds the contents, the segments and what lies around them.
func (a *analysis) search(ctx context.Context) error {
	c := a.scene
	c.exclude(a.in.organs()...)
	if a.in.Liver != nil {
		c.liver = c.cellsOf(a.in.Liver)
	}
	c.markSkeleton()
	c.lungLow, a.lungSeen = c.markLungs()
	if err := ctx.Err(); err != nil {
		return err
	}
	c.markGas()
	a.unclearDense = c.markDense(a.opts.DenseHu)
	a.levels = c.markLevels()
	var err error
	if a.loose, a.unclear, err = c.looseGas(ctx); err != nil {
		return err
	}
	if a.traced, err = c.trace(ctx); err != nil {
		return err
	}
	pouches, assessed := c.findPouches(a.traced)
	a.pouches = pouches
	a.owner = make([]int16, len(c.what))
	for id, t := range a.traced {
		for _, i := range t.cells {
			a.owner[i] = int16(id + 1) // #nosec G115 -- far fewer segments
		}
	}
	a.around, a.elsewhere = c.fatAround(a.traced, a.owner)
	a.out = &Bowel{OutpouchingsAssessed: round2(assessed)}
	return ctx.Err()
}

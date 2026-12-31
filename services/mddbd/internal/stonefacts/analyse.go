package stonefacts

import (
	"context"
	"errors"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/review"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// ErrMask marks a mask of another size than the series.
var ErrMask = errors.New("stonefacts: a mask does not belong to the series")

// ReasonNoFocus: the mask of the focus is empty.
const ReasonNoFocus = "noFocus"

// maxFocusVoxels bounds the lists that are made of the voxels of a focus.
const maxFocusVoxels = 1 << 20

// voxelBytes is the memory a voxel of a focus takes in the lists and sets that
// are made of it, and searchBytes one of the box around a collecting system.
const (
	voxelBytes  = 600
	searchBytes = 64
)

// Bytes is about the memory Analyse needs at most, without the masks and the
// voxels Reader holds itself. For a series that is no volume it is 0.
func Bytes(in Input) int64 {
	g, err := trunk.NewGeometry(in.Series)
	if err != nil || in.Focus == nil || in.Focus.Count() == 0 {
		return 0
	}
	focus := middleOfMask(g, in.Focus)
	planes := trunk.PlanesBytes(g, [2]float64{focus[2] - planesMm, focus[2] + planesMm})
	// The larger half of the picture, at every height a ray box reaches.
	low, high := g.Ends()
	half := g.Box(Vec{low[0], low[1], focus[2] - g.Largest()}, Vec{high[0], high[1], focus[2] + g.Largest()})
	need := planes + trunk.FieldBytes(g, half) + trunk.FieldBytes(g, focusBox(g, in.Focus, aroundMm)) + voxelBytes*in.Focus.Count()
	var later int64
	if in.Kidney != nil && in.Kidney.Count() > 0 {
		later = 48 * in.Kidney.Count()
		if _, box, ok := kidneyBox(g, in.Kidney); ok {
			later += review.Bytes(box) + trunk.FieldBytes(g, box)
		}
	}
	if in.CollectingSystem != nil && in.CollectingSystem.Count() > 0 {
		box := collectingBox(g, in.Focus, in.CollectingSystem)
		later = max(later, searchBytes*trunk.FieldBytes(g, box)/2)
	}
	return need + later
}

// middleOfMask is the middle of the box around a mask.
func middleOfMask(g *trunk.Geometry, m *segment.Mask) Vec {
	b, _ := m.Bounds()
	middle := func(r segment.Range) float64 { return float64(r.Start+r.End-1) / 2 }
	return g.Place(middle(b.Slices), middle(b.Rows), middle(b.Columns))
}

// Analyse measures a dense focus. What cannot be measured is nil with a reason
// beside it. The error is a *trunk.Refusal when nothing can be measured, wraps
// trunk.ErrOptions for options out of range, is ErrMask for a mask of another
// size, and is that of ctx after a cancellation.
func Analyse(ctx context.Context, in Input, opts Options) (*Facts, error) {
	o, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	g, err := trunk.NewGeometry(in.Series)
	if err != nil {
		return nil, err
	}
	for _, m := range []*segment.Mask{in.Focus, in.Kidney, in.CollectingSystem} {
		if m != nil && m.Dims() != in.Series.Dims {
			return nil, ErrMask
		}
	}
	if in.Focus == nil || in.Focus.Count() == 0 {
		return nil, trunk.Refuse(ReasonNoFocus, "the mask of the focus is empty")
	}
	if need := Bytes(in); need > o.MaxBytes || in.Focus.Count() > maxFocusVoxels {
		return nil, trunk.Refuse(trunk.ReasonTooLarge, "the focus of %d voxels needs %d bytes, more than allowed", in.Focus.Count(), need)
	}
	n, err := newNeighbourhood(ctx, in.Series, g, in.Focus, *o.FatHu)
	if err != nil {
		return nil, err
	}
	f := &Facts{Centre: spine.Place{Voxel: g.Voxel(n.centre), Mm: n.centre}, Side: in.Side, Size: n.size(in.Reviewed), Statement: Statement, Options: o}
	f.Density = n.density(&f.Size, &o)
	if err := f.skin(ctx, &in, n, &o); err != nil {
		return nil, err
	}
	f.Position = position(g, n.centre, in.Kidney)
	contrast := ""
	if in.Kidney != nil && in.Kidney.Count() > 0 {
		if contrast, err = f.Position.region(ctx, in.Series, g, in.Kidney, n.centre); err != nil {
			return nil, err
		}
	}
	if contrast == "" && in.ContrastAgent != nil && *in.ContrastAgent {
		contrast = reasonContrastAgent
	}
	// The images tell it only beside an outline of the kidney.
	f.contrastUnknown = contrast == "" && in.ContrastAgent == nil && (in.Kidney == nil || in.Kidney.Count() == 0 || f.Position.RegionReason == reasonRightAngles)
	f.Density.ContrastLimits, f.Density.ContrastReason = contrast != "", contrast
	f.CollectingSystem, err = collecting(ctx, g, n.region, in.Focus, in.CollectingSystem, f.sideways(), f.Position.Third == ThirdLower)
	if err != nil {
		return nil, err
	}
	f.PlanningFactors = f.factors(&o)
	f.OutcomeEstimates = f.estimates(&in, &o)
	return f, nil
}

func (f *Facts) sideways() float64 {
	if f.Side == SideRight {
		return -1
	}
	return 1
}

// skin finds the side of the body and casts the rays.
func (f *Facts) skin(ctx context.Context, in *Input, n *neighbourhood, o *Options) error {
	planes, err := newPlanes(ctx, in.Series, n.geometry, n.centre)
	if err != nil {
		return err
	}
	middle, ok := middleOf(planes)
	if f.Side != SideLeft && f.Side != SideRight {
		f.Side = SideLeft
		if n.centre[0] < middle {
			f.Side = SideRight
		}
	}
	at, inside := planes.At(n.centre)
	if !ok || !inside || !planes.Body[at] {
		f.SkinDistance.Reason = ReasonNoTrunk
		return nil
	}
	field, err := trunk.NewField(ctx, in.Series, n.geometry, rayBox(planes, n.centre, f.sideways()))
	if err != nil {
		return err
	}
	c := &caster{
		planes: planes, field: field, focus: in.Focus, kidney: in.Kidney, from: n.centre, sideways: f.sideways(), middle: middle, options: o,
	}
	f.SkinDistance = c.distance(n.resolution)
	return nil
}

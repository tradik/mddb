package bodycomp

import (
	"context"
	"fmt"
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// Bytes is about the memory Analyse needs at most for a series, without the
// voxels Reader holds itself. For a series that is no volume it is 0.
func Bytes(in Input) int64 {
	g, err := trunk.NewGeometry(in.Series)
	if err != nil {
		return 0
	}
	return trunk.PlanesBytes(g, trunk.Everything) + 6*segment.MaskBytes(in.Series.Dims)
}

// profileMm is the length of a step of the profile.
const profileMm = 10.0

// Analyse measures the trunk in a CT series. The error is a *trunk.Refusal when
// the series does not allow it, wraps trunk.ErrOptions for options out of range,
// and is that of ctx after a cancellation.
func Analyse(ctx context.Context, in Input, opts Options) (*Body, error) {
	o, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	g, err := trunk.NewGeometry(in.Series)
	if err != nil {
		return nil, err
	}
	if need := Bytes(in); need > o.MaxBytes {
		return nil, trunk.RefuseSize(need, o.MaxBytes)
	}
	p, err := trunk.NewPlanes(ctx, in.Series, g, trunk.Everything)
	if err != nil {
		return nil, err
	}
	b := &Body{Options: o, spine: in.Spine, ContrastAgent: in.ContrastAgent, Position: in.Position, StepMm: profileMm, Warnings: []string{}}
	if b.Position == "" {
		b.Position = positionOf(in.Series.ColumnDirection)
	}
	places := columns(p, in.Spine, o.BoneHu)
	if b.stack, err = newStack(ctx, p, places, &o); err != nil {
		return nil, err
	}
	z, basis, ok := referenceLevel(&in, p, places, &b.stack, &o)
	if !ok {
		return nil, trunk.Refuse(trunk.ReasonNoBody, "the scan shows no abdomen: no cross-section of the trunk without lung")
	}
	b.reference(p, z, basis)
	b.profile()
	b.warn(places)
	low, high := g.Ends()
	b.field = [2]float64{high[0] - low[0], high[1] - low[1]}
	at, _ := p.At(trunk.Vec{p.First[0], p.First[1], z})
	_, _, plane := p.Grid.Place(at)
	b.Classes, err = masks(ctx, p, classify(p, plane, places[plane], &o).class, z)
	return b, err
}

// positionOf reads the position from the picture: its lower edge is the table.
func positionOf(down trunk.Vec) string {
	const mostly = 0.7
	switch {
	case down[1] > mostly:
		return PositionSupine
	case down[1] < -mostly:
		return PositionProne
	case down[0] > mostly:
		return PositionLeftSide
	case down[0] < -mostly:
		return PositionRightSide
	}
	return PositionUnknown
}

func (b *Body) reference(p *trunk.Planes, z float64, basis string) {
	slab := b.Options.SlabMm
	b.Reference = Reference{
		Level: b.Options.Level, LevelCertain: basis == BasisVertebra, Basis: basis, ZMm: z, Slice: sliceAt(p, z), SlabMm: slab,
		AtLevel: b.stack.at(z, b.stack.step/2, slab, &b.Options), Slab: b.stack.at(z, slab, slab, &b.Options),
	}
}

// profile lists the steps from the head to the feet and adds up the abdomen.
func (b *Body) profile() {
	s := &b.stack
	low, high, _ := s.span()
	b.Totals = s.totals(low, high, b.Options.SlabMm)
	top := s.planes[len(s.planes)-1].z + s.step/2
	for z := top - profileMm/2; z > s.planes[0].z-s.step/2; z -= profileMm {
		r, cut, _, n := s.mean(z-profileMm/2, z+profileMm/2)
		if n == 0 {
			continue
		}
		digit := func(which int) float64 { return math.Round(10*r[which]) / 10 }
		b.Profile = append(b.Profile, Step{
			ZMm: math.Round(10*z) / 10, BodyAreaCm2: digit(bodyArea), CircumferenceMm: digit(tape),
			SubcutaneousFatCm2: digit(subcutaneousArea), VisceralFatCm2: digit(visceralArea), MuscleCm2: digit(muscleArea),
			OutlineCut: cut, Counted: within(z, low, high),
		})
	}
	for i := range s.planes {
		if p := &s.planes[i]; within(p.z, low, high) {
			b.ArmsBeside, b.OutlineCut = b.ArmsBeside || p.arms, b.OutlineCut || p.cut
		}
	}
}

func (b *Body) warn(places []column) {
	say := func(format string, args ...any) { b.Warnings = append(b.Warnings, fmt.Sprintf(format, args...)) }
	switch b.Reference.Basis {
	case BasisKidneyPoles:
		say("The name of the vertebra is not certain. The areas are measured at the lower ends of the kidneys, near %s in most adults.", b.Options.Level)
	case BasisIliacCrest:
		say("The name of the vertebra is not certain. The areas are measured %d mm above the iliac wings, near %s in most adults.", CrestToLevelMm, DefaultLevel)
	case BasisMiddle:
		say("No landmark for the level was found. The areas are measured in the middle of the part of the abdomen that the scan shows.")
	}
	if b.OutlineCut {
		say("The body reaches beyond the scanned field. Areas and sizes marked as lower bounds are at least as large as stated.")
	}
	if b.ArmsBeside {
		say("Arms lie beside the trunk and are left out.")
	}
	if !places[0].known {
		say("The spine was not found, so fat between the muscles of the back is counted as visceral fat.")
	}
	if b.ContrastAgent != nil && *b.ContrastAgent {
		say("The series was made with contrast agent, which raises the density of muscle.")
	}
}

// crossing says how the voxels of a series lie against a plane of the patient.
type crossing struct {
	*trunk.Planes
	z float64
	// half is half a slice along the patient, whichever way the slices run.
	half  float64
	class []uint8
}

// misses reports whether a row stays away from the plane. Most slices of a stack
// along the body do.
func (c *crossing) misses(slice, row int) bool {
	off := func(column float64) float64 { return c.Place(float64(slice), float64(row), column)[2] - c.z }
	first, end := off(0), off(float64(c.Dims.Columns-1))
	return min(first, end) >= c.half || max(first, end) < -c.half
}

// classAt is the class of a voxel in the plane, outside for one that is not in it.
func (c *crossing) classAt(slice, row, column int) uint8 {
	at := c.Place(float64(slice), float64(row), float64(column))
	near := at[2]-c.z >= -c.half && at[2]-c.z < c.half
	at[2] = c.First[2]
	if cell, ok := c.At(at); near && ok {
		return c.class[cell]
	}
	return outside
}

// masks turns the classes of a plane into voxels of the slice at a height.
func masks(ctx context.Context, p *trunk.Planes, class []uint8, z float64) (map[string]*segment.Mask, error) {
	out := map[string]*segment.Mask{}
	for _, name := range classNames {
		out[name], _ = segment.NewMask(p.Dims) // the dimensions were checked before
	}
	half := (math.Abs(p.Steps[0][2]) + math.Abs(p.Steps[1][2]) + math.Abs(p.Steps[2][2])) / 2
	c := &crossing{Planes: p, z: z, half: half, class: class}
	for slice := range p.Dims.Slices {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for row := range p.Dims.Rows {
			if !c.misses(slice, row) {
				c.draw(out, slice, row)
			}
		}
	}
	return out, nil
}

// draw adds the voxels of a row to the masks of their classes.
func (c *crossing) draw(out map[string]*segment.Mask, slice, row int) {
	for column := range c.Dims.Columns {
		if is := c.classAt(slice, row, column); is != outside {
			out[classNames[is]].Add(slice, segment.Run{Row: row, Start: column, End: column + 1})
		}
	}
}

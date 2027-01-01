package wall

import (
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/stats"
)

const (
	// grooveDown and grooveUp enclose the heights that are looked at, from the
	// upper border of the pubic bones.
	grooveDown, grooveUp = 20, 10
	// grooveFrom and grooveTo are how far to the side the cord and the vessels
	// below the ligament run.
	grooveFrom, grooveTo = 15, 70
	// grooveOff is how far in mm beyond the muscles something must lie.
	grooveOff = 2
	// leastGroovePlanes is the least number of planes to compare the sides on.
	leastGroovePlanes = 4
	// leastGrooveGasMl of gas in a groin is no noise.
	leastGrooveGasMl = 0.3
	// enlarged is the part of the least calibre from which a larger volume than
	// on the other side counts.
	enlarged = 0.7
	// usualAsymmetryMl is about how much two normal groins differ.
	usualAsymmetryMl = 3
)

// grooveSide is what was found on one side.
type grooveSide struct {
	cells        []int
	ml, gasMl    float64
	area, radius []float64 // of every plane
	surfaceMl    float64
	centre       Vec
}

const (
	reasonNoPelvis = "the pubic bones and both femoral heads are not in the scan or were not found"
	reasonGroinCut = "the scan does not show the region in front of the pubic bones as a whole"
)

// groins measures what lies in the fat in front of the pubic bones.
func (b *baseline) groins(ctx context.Context, bone *pelvis, t tones, voxel float64) (Groin, [2]*grooveSide, error) {
	out := Groin{Reason: reasonNoPelvis}
	var sides [2]*grooveSide
	if bone == nil {
		return out, sides, nil
	}
	out.Reason = reasonGroinCut
	var planes []int
	for z := range b.Grid.NZ {
		if at := b.Height(z); at >= bone.top-grooveDown && at <= bone.top+grooveUp && b.valid[z] && b.CutMm(z) == 0 {
			planes = append(planes, z)
		}
	}
	if len(planes) < leastGroovePlanes {
		return out, sides, nil
	}
	found := make([][2]*grooveSide, len(planes))
	parts := *b.Planes
	parts.Grid.NZ = len(planes)
	if err := parts.Each(ctx, func(i int) { found[i] = b.groove(planes[i], bone, t) }); err != nil {
		return out, sides, err
	}
	for side := range sides {
		s := &grooveSide{}
		for _, f := range found {
			s.add(f[side])
		}
		sides[side] = s
	}
	out.Assessable, out.Reason = true, ""
	out.Right, out.Left = sides[0].result(b, voxel), sides[1].result(b, voxel)
	left, right := out.Left.VolumeMl, out.Right.VolumeMl
	out.AsymmetryMl = &Value{
		Value: round1(left.Value - right.Value), Unit: "ml",
		Uncertainty: stats.Combine(1, stats.Of("left", left.Uncertainty), stats.Of("right", right.Uncertainty), stats.Term{Source: stats.SourceMethod, PlusMinus: usualAsymmetryMl}),
	}
	return out, sides, nil
}

// groove finds the structures in the fat beyond the muscles in one plane. What
// a thin border encloses belongs to them, so a protrusion of fat counts.
func (b *baseline) groove(z int, bone *pelvis, t tones) [2]*grooveSide {
	g := b.Layer()
	set := b.grooveSet(z, bone, t)
	g.FillHoles(set)
	set = trunk.Open(&g, set, strandBesideMm)
	inner := g.Distances(set, true)
	parts := [2][][]int32{}
	for _, part := range g.Components(set, 1) {
		x, _ := b.Cell(int(part[0]))
		side := 0
		if x > bone.middle {
			side = 1
		}
		parts[side] = append(parts[side], part)
	}
	return [2]*grooveSide{b.grooveParts(z, parts[0], inner), b.grooveParts(z, parts[1], inner)}
}

// grooveSet are the cells of one plane with soft tissue or gas in the region in
// front of the pubic bones and beyond the muscles.
func (b *baseline) grooveSet(z int, bone *pelvis, t tones) []bool {
	g := b.Layer()
	body, values := b.Grid.Layer(b.Body, z), b.LayerOf(z)
	set := make([]bool, len(body))
	front := (bone.heads[0][1] + bone.heads[1][1]) / 2
	for i, d := range g.Distances(body, true) {
		x, y := b.Cell(i)
		dx, dy := x-b.centre[z][0], y-b.centre[z][1]
		ray := (int(math.Round(math.Atan2(dx, -dy)/(2*math.Pi)*rays)) + rays) % rays
		aside := math.Abs(x - bone.middle)
		room := body[i] && d > skinDeep*skinDeep && y < front && aside >= grooveFrom && aside <= grooveTo &&
			math.Hypot(dx, dy) > b.outer[z][ray]+grooveOff
		v := float64(values[i])
		set[i] = room && (v >= t.at(layerPart) || v < gasHu)
	}
	return set
}

// grooveParts adds up the structures on one side of a plane. inner are the
// squared distances of their cells from the border.
func (b *baseline) grooveParts(z int, parts [][]int32, inner []float32) *grooveSide {
	g, values := b.Layer(), b.LayerOf(z)
	cell := g.Size[0] * g.Size[1]
	s := &grooveSide{}
	largest, radius := 0.0, 0.0
	for _, part := range parts {
		largest = max(largest, float64(len(part))*cell/100)
		s.surfaceMl += math.Sqrt(4*math.Pi*float64(len(part))*cell) * b.Grid.Size[2] / 1000
		for _, i := range part {
			radius = max(radius, math.Sqrt(float64(inner[i])))
			s.cells = append(s.cells, z*len(inner)+int(i))
			ml := b.Grid.CellVolume() / 1000
			s.ml += ml
			if values[i] < gasHu {
				s.gasMl += ml
			}
			x, y := b.Cell(int(i))
			s.centre[0], s.centre[1], s.centre[2] = s.centre[0]+x*ml, s.centre[1]+y*ml, s.centre[2]+b.Height(z)*ml
		}
	}
	s.area, s.radius = []float64{largest}, []float64{radius}
	return s
}

func (s *grooveSide) add(o *grooveSide) {
	s.cells = append(s.cells, o.cells...)
	s.ml, s.gasMl, s.surfaceMl = s.ml+o.ml, s.gasMl+o.gasMl, s.surfaceMl+o.surfaceMl
	s.area, s.radius = append(s.area, o.area...), append(s.radius, o.radius...)
	for axis := range s.centre {
		s.centre[axis] += o.centre[axis]
	}
}

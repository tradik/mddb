package bodycomp

import (
	"context"
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
)

// raw are the numbers of a plane, or their mean over several.
type raw [rawCount]float64

const (
	bodyArea = iota // cm²
	tape            // mm
	deep            // mm
	wide            // mm
	subcutaneousArea
	visceralArea
	intermuscularArea
	muscleArea
	muscleSum    // HU·cm²
	muscleSquare // HU²·cm²
	// The same areas with every band narrower and wider by bandStep.
	subcutaneousLow
	subcutaneousHigh
	visceralLow
	visceralHigh
	muscleLow
	muscleHigh
	// Fat and muscle within one cell of the inner border of the wall.
	wallFat
	wallMuscle
	// Cells of a class with another one beside them.
	subcutaneousEdge
	visceralEdge
	muscleEdge
	rawCount
)

// bandStep is how far the limits of the bands are moved in HU to see how much
// the areas depend on them.
const bandStep = 10

// plane is a measured plane.
type plane struct {
	raw
	z float64
	// cut: the outline is cut off; cutDeep: the muscles are, too.
	cut, cutDeep bool
	arms         bool
	// counted: a plane of the abdomen, without lung and legs.
	counted bool
}

// stack are the planes from the feet to the head, step mm apart.
type stack struct {
	planes []plane
	step   float64
	cell   float64
}

const (
	// lungLow and lungHigh enclose the values of lung. Gas in bowel is lower.
	lungLow, lungHigh = -950, -600
	// lungPart is the part of the area of the body from which a plane belongs to
	// the chest.
	lungPart = 0.05
	// cutDeepMm is the distance from the border of the field at which muscle
	// counts as cut off.
	cutDeepMm = 5
)

func newStack(ctx context.Context, p *trunk.Planes, columns []column, o *Options) (stack, error) {
	s := stack{planes: make([]plane, p.Grid.NZ), step: p.Grid.Size[2], cell: p.Grid.Size[0]}
	err := p.Each(ctx, func(z int) { s.planes[z] = measurePlane(p, z, columns[z], o) })
	return s, err
}

func measurePlane(p *trunk.Planes, z int, c column, o *Options) plane {
	out := plane{z: p.Height(z), cut: p.CutMm(z) > 0, arms: p.ArmsCm2[z] > 0}
	body, values := p.Grid.Layer(p.Body, z), p.LayerOf(z)
	area := p.Grid.Size[0] * p.Grid.Size[1] / 100
	parts := classify(p, z, c, o)
	lung := 0.0
	for i, in := range body {
		if !in {
			continue
		}
		hu := float64(values[i])
		out.raw[bodyArea] += area
		if hu >= lungLow && hu <= lungHigh {
			lung += area
		}
		out.count(parts, i, hu, area, o)
		if at := edges[parts.class[i]]; at != 0 && parts.atEdge(i, p.Grid.NX) {
			out.raw[at] += area
		}
	}
	out.outline(p, body)
	out.counted = out.raw[bodyArea] > 0 && !p.Legs[z] && lung < lungPart*out.raw[bodyArea]
	if out.cut {
		g := p.Layer()
		near := g.Distances(parts.inside, false)
		out.cutDeep = slices.ContainsFunc(p.CutCells(z), func(i int) bool { return near[i] <= cutDeepMm*cutDeepMm })
	}
	return out
}

func (b Band) wider(by float64) Band { return Band{b.Min - by, b.Max + by} }

var edges = map[uint8]int{subcutaneous: subcutaneousEdge, visceral: visceralEdge, muscle: muscleEdge}

// atEdge reports whether a cell beside cell i, which is not at the border of
// the plane, has another class.
func (p *parts) atEdge(i, columns int) bool {
	for _, j := range [4]int{i - 1, i + 1, i - columns, i + columns} {
		if j >= 0 && j < len(p.class) && p.class[j] != p.class[i] {
			return true
		}
	}
	return false
}

// count adds a cell to the areas.
func (r *plane) count(p *parts, i int, hu, area float64, o *Options) {
	add := func(to int, ok bool) {
		if ok {
			r.raw[to] += area
		}
	}
	fat := func(own, low, high int) {
		add(own, !p.blurred[i] && o.FatHu.Holds(hu))
		add(low, !p.blurred[i] && o.FatHu.wider(-bandStep).Holds(hu))
		add(high, !p.blurred[i] && o.FatHu.wider(bandStep).Holds(hu))
	}
	switch p.compartment[i] {
	case subcutaneous:
		fat(subcutaneousArea, subcutaneousLow, subcutaneousHigh)
	case visceral:
		fat(visceralArea, visceralLow, visceralHigh)
	}
	add(intermuscularArea, p.class[i] == intermuscular)
	if p.class[i] == muscle {
		r.raw[muscleArea] += area
		r.raw[muscleSum] += hu * area
		r.raw[muscleSquare] += hu * hu * area
	}
	if p.tissue[i] == muscle {
		add(muscleLow, o.MuscleHu.wider(-bandStep).Holds(hu))
		add(muscleHigh, o.MuscleHu.wider(bandStep).Holds(hu))
	}
	if p.nearWall[i] {
		add(wallFat, p.class[i] == visceral || p.class[i] == intermuscular)
		add(wallMuscle, p.class[i] == muscle || p.class[i] == other && o.MuscleHu.Holds(hu))
	}
}

// outline measures the size of the body.
func (r *plane) outline(p *trunk.Planes, body []bool) {
	ends := rowEnds(p.Grid.NX, body)
	if len(ends) == 0 {
		return
	}
	left, right := math.Inf(1), math.Inf(-1)
	for i := range ends {
		x, y := p.Cell(int(ends[i][1])*p.Grid.NX + int(ends[i][0]))
		ends[i] = [2]float64{x, y}
		left, right = min(left, x), max(right, x)
	}
	r.raw[wide], r.raw[deep] = right-left+p.Grid.Size[0], ends[len(ends)-1][1]-ends[0][1]+p.Grid.Size[1]
	// The hull runs through the middles of the cells, a quarter of a
	// cell inside on average, as it goes along the outermost ones.
	r.raw[tape] = hullLength(ends) + math.Pi*(p.Grid.Size[0]+p.Grid.Size[1])/4
}

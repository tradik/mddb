package entheses

import (
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
	"mddb/internal/closeup"
)

const (
	// levelMm is how far above the femoral heads the iliopsoas is measured, and
	// belowSpineMm how far below the iliac spine at least.
	levelMm, belowSpineMm = 60, 10
	// slabMm is the thickness that is averaged.
	slabMm = 5
	// tipMm is how far inside of the front end of the bone the muscle begins.
	tipMm = 3
	// What is looked at from the front end of the bone: to the inside, to the front
	// and to the back.
	muscleIn, muscleFront, muscleBack = 90, 45, 70
	// splitMm is half the width of a bridge to other tissue that is cut, and
	// splitOff by how much it is changed to see how much the area depends on it.
	splitMm, splitOff = 5.0, 1.5
	// mostSpread is the part by which the area may depend on it.
	mostSpread = 0.25
	// leastAreaCm2 and mostAreaCm2 are the limits of what is taken for the muscle.
	leastAreaCm2, mostAreaCm2 = 3, 40
	// coreMm is how far from its edge the density is taken.
	coreMm = 3
	// aboveSoft is up to how far above its usual value soft tissue reaches.
	aboveSoft = 80
)

const (
	levelText          = "across the body, 60 mm above the middles of the femoral heads, or 10 mm below the iliac spine where that is lower"
	reasonNoLevel      = "the scan does not show the level"
	reasonNoMuscle     = "no muscle was found inside of the iliac bone"
	reasonNotSeparable = "the muscle touches other tissue, and its area depends too much on where it is cut"
	basisCut           = "where the muscle is cut from what touches it"
	basisEdge          = "edge of the muscle moved by half a voxel"
	basisNoise         = "noise of the scan"
	basisEven          = "evenness of the densities over the scan"
)

// levelOf is the height above the heads at which both sides are measured.
func levelOf(heads, spines [2]Vec) float64 {
	return min(levelMm, spines[0][2]-heads[0][2]-belowSpineMm, spines[1][2]-heads[1][2]-belowSpineMm)
}

// layer is the mean of a few planes of the view as a grid of its own.
func (s *scene) layer(up float64) (grid cells.Grid, hu []float64, bone []bool, ok bool) {
	grid = cells.Grid{NX: s.Grid.NX, NY: s.Grid.NY, NZ: 1, Size: s.Grid.Size}
	low, _ := s.Cell(Vec{s.head[0], s.head[1], s.head[2] + up - slabMm/2})
	_, _, from := s.Grid.Place(low)
	n := grid.Count()
	if s.head[2]+up+slabMm > s.Place(len(s.Hu) - 1)[2] {
		return grid, nil, nil, false
	}
	hu, bone = make([]float64, n), make([]bool, n)
	count := int(slabMm / s.mm)
	for z := from; z < from+count; z++ {
		for i := range n {
			hu[i] += float64(s.Hu[z*n+i]) / float64(count)
			bone[i] = bone[i] || s.bone[z*n+i]
		}
	}
	return grid, hu, bone, true
}

// frontEnd is the front end of the iliac bone in a layer, ok false without one.
func (s *scene) frontEnd(bone []bool) (tip Vec, ok bool) {
	front := math.Inf(1)
	for i, in := range bone {
		if p := s.Place(i); in && p[1] < front && s.aside(p) > s.aside(s.head)-40 {
			tip, front = p, p[1]
		}
	}
	return tip, !math.IsInf(front, 1)
}

// softBeside are the cells of a layer with the value of soft tissue, inside of the
// front end of the iliac bone.
func (s *scene) softBeside(tip Vec, hu []float64, bone []bool) []bool {
	middle := (s.pelvis.FatHu + s.soft) / 2
	soft := make([]bool, len(hu))
	for i, v := range hu {
		p := s.Place(i)
		in := (tip[0] - p[0]) * s.out
		soft[i] = !bone[i] && v >= middle && v <= s.soft+aboveSoft && in >= tipMm && in <= muscleIn && p[1] >= tip[1]-muscleFront && p[1] <= tip[1]+muscleBack
	}
	return soft
}

// muscle measures the iliopsoas of a side.
func (s *scene) muscle(up float64) Muscle {
	grid, hu, bone, ok := s.layer(up)
	if !ok {
		return Muscle{Reason: reasonNoLevel}
	}
	tip, ok := s.frontEnd(bone)
	if !ok {
		return Muscle{Reason: reasonNoMuscle}
	}
	soft := s.softBeside(tip, hu, bone)
	// The largest part that hangs together over bridges wider than twice some mm.
	cut := func(mm float64) []int32 { return grid.Largest(trunk.Open(&grid, soft, mm)) }
	now, less, more := cut(splitMm), cut(splitMm+splitOff), cut(splitMm-splitOff)
	area := func(part []int32) float64 { return float64(len(part)) * s.mm * s.mm / 100 }
	cm2 := area(now)
	if cm2 < leastAreaCm2 {
		return Muscle{Reason: reasonNoMuscle}
	}
	if cm2 > mostAreaCm2 || max(area(more)-cm2, cm2-area(less)) > mostSpread*cm2 {
		return Muscle{Reason: reasonNotSeparable}
	}
	set := grid.SetOf(now)
	edge, centre := s.outlineOf(&grid, now, set)
	centre[2] = s.head[2] + up
	blur := s.InPlaneMm / 2
	m := Muscle{Centre: new(s.Where(centre)), AreaCm2: new(measured.New(cm2, 1,
		measured.Source{Basis: basisCut, Minus: cm2 - area(less), Plus: area(more) - cm2},
		measured.Even(basisEdge, float64(edge)*s.mm*blur/100)).NotBelow(0))}
	sum, n := 0.0, 0.0
	for i, d := range grid.Distances(set, true) {
		if set[i] && d > coreMm*coreMm {
			sum, n = sum+hu[i], n+1
		}
	}
	if n > 0 {
		m.MeanHu = new(measured.New(sum/n, 0, measured.Even(basisNoise, 2*s.noise/math.Sqrt(n)), measured.Even(basisEven, closeup.AccuracyHu)))
	}
	return m
}

// outlineOf counts the sides of the cells at the edge of a part of a layer, and
// finds its middle.
func (s *scene) outlineOf(grid *cells.Grid, part []int32, set []bool) (edge int, centre Vec) {
	for _, i := range part {
		grid.Neighbours(int(i), func(j int) {
			if !set[j] {
				edge++
			}
		})
		centre = trunk.Along(centre, s.Place(int(i)), 1/float64(len(part)))
	}
	return edge, centre
}

// between compares the sides.
func between(right, left *Value, digits int, factor float64) *Difference {
	if right == nil || left == nil {
		return nil
	}
	c := measured.Between(*right, *left, digits, factor)
	d := &Difference{Value: Value{Value: c.Change, Uncertainty: c.Uncertainty}, BeyondMeasurementError: c.BeyondMeasurementError}
	if mean := (right.Value + left.Value) / 2; mean != 0 {
		d.Percent = measured.Rounded(100*c.Change/math.Abs(mean), 0)
	}
	return d
}

package bodycomp

import (
	"math"

	"mddb/internal/bodycomp/measured"
)

// What a source of error accounts for.
const (
	basisEdge     = "a quarter of a cell at the outline"
	basisTissue   = "half a cell at the edges between tissues"
	basisCell     = "the size of a cell"
	basisBand     = "limits of the density band moved by 10 HU"
	basisWall     = "the inner border of the muscles moved by one cell"
	basisLevel    = "the level moved by one slab up or down"
	basisNoise    = "the spread of the values and their number"
	basisAccuracy = "agreement of the density scale between scans"
	basisInputs   = "the errors of the two areas"
	basisEnds     = "the ends of the range moved by one slab"
)

// effective is how many neighbouring cells count as one independent value of
// the noise.
const effective = 8

// mean is the mean of the planes between two heights, each by its part in them.
// n is 0 when there is none.
func (s *stack) mean(low, high float64) (out raw, cut, deepCut bool, n float64) {
	for i := range s.planes {
		p := &s.planes[i]
		part := min(high, p.z+s.step/2) - max(low, p.z-s.step/2)
		if part <= 0 || p.raw[bodyArea] == 0 {
			continue
		}
		for j, v := range p.raw {
			out[j] += v * part
		}
		n += part
		cut, deepCut = cut || p.cut, deepCut || p.cutDeep
	}
	for j := range out {
		out[j] /= max(n, 1e-9)
	}
	return out, cut, deepCut, n
}

// density is the mean density of muscle.
func (r *raw) density() float64 { return r[muscleSum] / r[muscleArea] }

// at measures the planes within half mm of a height. slab is how far the level
// is moved to see what depends on it.
func (s *stack) at(z, half, slab float64, o *Options) Measures {
	own, cut, deepCut, _ := s.mean(z-half, z+half)
	var moved []raw
	for _, to := range [2]float64{z - slab, z + slab} {
		if r, _, _, n := s.mean(to-half, to+half); n > 0 {
			moved = append(moved, r)
		}
	}
	level := func(of func(*raw) float64) measured.Source {
		out := measured.Source{Basis: basisLevel, Common: true}
		for i := range moved {
			change := of(&moved[i]) - of(&own)
			out.Minus, out.Plus = max(out.Minus, -change), max(out.Plus, change)
		}
		return out
	}
	value := func(which, digits int, bound bool, sources ...measured.Source) measured.Value {
		sources = append(sources, level(func(r *raw) float64 { return r[which] }))
		v := measured.New(own[which], digits, sources...).NotBelow(0)
		v.LowerBound = bound
		return v
	}
	edge := measured.Even(basisEdge, own[tape]*s.cell/4/100)
	cell := measured.Even(basisCell, s.cell)
	border := func(which int) measured.Source { return measured.Even(basisTissue, own[which]/2) }
	band := func(which, low, high int) measured.Source {
		return measured.Source{Basis: basisBand, Minus: max(0, own[which]-own[low]), Plus: max(0, own[high]-own[which])}
	}
	m := Measures{
		BodyAreaCm2:       value(bodyArea, 1, cut, edge),
		CircumferenceMm:   value(tape, 0, cut, measured.Even(basisCell, math.Pi*s.cell/2)),
		AnteroposteriorMm: value(deep, 0, cut, cell),
		TransverseMm:      value(wide, 0, cut, cell),
		SubcutaneousFatCm2: value(subcutaneousArea, 1, cut,
			band(subcutaneousArea, subcutaneousLow, subcutaneousHigh), border(subcutaneousEdge)),
		VisceralFatCm2: value(visceralArea, 1, deepCut,
			band(visceralArea, visceralLow, visceralHigh), border(visceralEdge), measured.Even(basisWall, own[wallFat]/2)),
		IntermuscularFatCm2: value(intermuscularArea, 1, deepCut, measured.Even(basisWall, own[wallFat]/2)),
		MuscleCm2: value(muscleArea, 1, deepCut,
			band(muscleArea, muscleLow, muscleHigh), border(muscleEdge), measured.Even(basisWall, own[wallMuscle]/2)),
		OutlineCut: cut,
	}
	if own[muscleArea] > 0 {
		m.MuscleHu = s.muscleDensity(&own, half, level((*raw).density), o)
	}
	m.VisceralToSubcutaneous = ratio(m.VisceralFatCm2, m.SubcutaneousFatCm2)
	return m
}

func (s *stack) muscleDensity(own *raw, half float64, level measured.Source, o *Options) *measured.Value {
	mean := own.density()
	spread := math.Sqrt(max(0, own[muscleSquare]/own[muscleArea]-mean*mean))
	n := own[muscleArea] * 100 / (s.cell * s.cell) * max(1, 2*half/s.step) / effective
	v := measured.New(mean, 1,
		measured.Even(basisNoise, 2*spread/math.Sqrt(max(1, n))), measured.Even(basisAccuracy, o.DensityAccuracyHu), level)
	return &v
}

// ratio is a by b with the errors of both. The common shift of the level moves
// both, so counting it in each is the larger bound.
func ratio(a, b measured.Value) *measured.Value {
	if a.LowerBound || b.LowerBound || b.Uncertainty.Low <= 0 {
		return nil
	}
	r := a.Value / b.Value
	below := math.Hypot((a.Value-a.Uncertainty.Low)/b.Value, r-a.Value/b.Uncertainty.High)
	above := math.Hypot((a.Uncertainty.High-a.Value)/b.Value, a.Value/b.Uncertainty.Low-r)
	v := measured.New(r, 2, measured.Source{Basis: basisInputs, Minus: below, Plus: above}).NotBelow(0)
	return &v
}

// totals adds up the planes between two heights.
func (s *stack) totals(low, high, slab float64) Totals {
	own, cut, deepCut, length := s.mean(low, high)
	top, _, _, _ := s.mean(high-s.step, high)
	bottom, _, _, _ := s.mean(low, low+s.step)
	const toMl = 0.1 // cm²·mm
	volume := func(which, below, above int, bound bool, basis string, more float64) measured.Value {
		sources := []measured.Source{
			measured.Even(basis, more*length*toMl),
			{Basis: basisEnds, Common: true, Minus: slab * math.Abs(top[which]-bottom[which]) * toMl, Plus: slab * math.Abs(top[which]-bottom[which]) * toMl},
		}
		if below != which {
			sources = append(sources, measured.Source{
				Basis: basisBand, Minus: max(0, own[which]-own[below]) * length * toMl, Plus: max(0, own[above]-own[which]) * length * toMl,
			})
		}
		v := measured.New(own[which]*length*toMl, 0, sources...).NotBelow(0)
		v.LowerBound = bound
		return v
	}
	return Totals{
		UpperZMm: measured.Rounded(high, 1), LowerZMm: measured.Rounded(low, 1),
		BodyMl:            volume(bodyArea, bodyArea, bodyArea, cut, basisEdge, own[tape]*s.cell/4/100),
		SubcutaneousFatMl: volume(subcutaneousArea, subcutaneousLow, subcutaneousHigh, cut, basisTissue, own[subcutaneousEdge]/2),
		VisceralFatMl:     volume(visceralArea, visceralLow, visceralHigh, deepCut, basisTissue, math.Hypot(own[wallFat]/2, own[visceralEdge]/2)),
	}
}

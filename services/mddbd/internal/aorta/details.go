package aorta

import (
	"context"
	"math"
)

// details is what lies inside the outline of a cross-section.
type details struct {
	// lumen is the value of the blood.
	lumen float64
	// hidden are the directions in which bone or another vessel with contrast
	// agent touches the wall, so that calcium in it cannot be told apart.
	hidden [rays]bool
	// layer is the thickness in mm of what does not take up contrast agent
	// between the blood and the outer wall.
	layer [rays]float64
	// dense is how much denser in HU the outer mm are than the middle, NaN where
	// that cannot be said.
	dense [rays]float64
	inside
}

const (
	hiddenFrom, hiddenTo = 2.5, 6.0 // mm outside the outline
	hiddenBeside         = 2        // directions on each side
	denseFrom, denseTo   = 4.0, 1.0 // mm inside the outline
	// denseCalcium above soft tissue is no blood but calcium.
	denseCalcium = 70
	denseCore    = 0.55 // of the radius
)

// look fills in the details of all cross-sections.
func (v *vessel) look(ctx context.Context, f *field) error {
	err := parallel(ctx, len(v.sections), func(i int) { v.lookAt(f, i) })
	if err == nil && !v.contrast {
		v.calmDense()
	}
	return err
}

// lookAt fills in the details of one cross-section.
func (v *vessel) lookAt(f *field, i int) {
	s := &v.sections[i]
	if i%perStation == 0 {
		s.errors = v.errorsOf(f, i)
	}
	reach := s.shape.longest/2 + math.Hypot(s.shape.x, s.shape.y) + gridMargin
	p := f.patchAt(&s.frame, reach)
	radius := s.shape.equivalent() / 2
	s.lumen = p.middle(0.5 * radius)
	s.inside = f.insideOf(s, v, reach)
	if v.contrast {
		s.lumen = s.bright
	}
	v.hide(s, p)
	if v.contrast {
		v.lookForLayer(s, p)
		return
	}
	v.lookForDense(s, p)
}

// hide marks the directions in which something dense touches the wall, or does so
// close beside.
func (v *vessel) hide(s *section, p *patch) {
	var touches [rays]bool
	for ray := range rays {
		r := s.radii[ray]
		touches[ray] = sumsOf(p.ray(ray), fatValue, densest).mean(at(r+hiddenFrom), at(r+hiddenTo)) > v.soft+boneAboveSoft
	}
	for ray := range rays {
		for d := -hiddenBeside; d <= hiddenBeside; d++ {
			s.hidden[ray] = s.hidden[ray] || touches[(ray+d+rays)%rays]
		}
	}
}

// lookForLayer measures what does not take up contrast agent, where the edge
// shows.
func (v *vessel) lookForLayer(s *section, p *patch) {
	for ray := range rays {
		s.dense[ray] = math.NaN()
		s.layer[ray] = v.layerOn(p.ray(ray), s.radii[ray], s.lumen)
		if s.edge[ray] < clearEdge {
			s.layer[ray] = 0
		}
	}
}

// lookForDense compares the outer mm with the middle, where nothing disturbs them.
func (v *vessel) lookForDense(s *section, p *patch) {
	radius := s.shape.equivalent() / 2
	core := p.middle(denseCore * radius)
	for ray := range rays {
		line, r := p.ray(ray), s.radii[ray]
		s.dense[ray] = math.NaN()
		from, to := at(r-denseFrom), at(r-denseTo)
		if s.edge[ray] >= clearEdge && !s.hidden[ray] && from > 0 && highest(line[from:to+1]) < v.soft+denseCalcium {
			s.dense[ray] = sumsOf(line, fatValue, densest).mean(from, to+1) - core
		}
	}
}

// at is the sample at a radius.
func at(radius float64) int { return int(math.Round(radius / radiusStep)) }

func highest(values []float64) float64 {
	out := math.Inf(-1)
	for _, v := range values {
		out = max(out, v)
	}
	return out
}

// layerOn is the distance from the outer wall to the blood on a ray. Calcium
// belongs to the wall.
func (v *vessel) layerOn(line []float64, radius, lumen float64) float64 {
	for k := min(at(radius), len(line)-1); k >= 0; k-- {
		if line[k] >= (lumen+v.soft)/2 && line[k] < lumen+calciumAboveBlood {
			// Beside calcium a sample on its slope has the value of blood.
			if k < 3 || line[k-3] >= (lumen+v.soft)/2 {
				return max(0, radius-float64(k)*radiusStep)
			}
		}
	}
	return radius
}

// calmDense averages the densities near the wall over neighbouring directions
// and cross-sections, since a few voxels are mostly noise.
func (v *vessel) calmDense() {
	before := make([][rays]float64, len(v.sections))
	for i := range v.sections {
		before[i] = v.sections[i].dense
	}
	for i := range v.sections {
		for ray := range rays {
			sum, n := denseAround(before, i, ray)
			if v.sections[i].dense[ray] = math.NaN(); n > denseRays && !math.IsNaN(before[i][ray]) {
				v.sections[i].dense[ray] = sum / n
			}
		}
	}
}

// denseRays and denseSections are how many directions and cross-sections on each
// side a density near the wall is averaged over.
const denseRays, denseSections = 4, 1

// denseAround adds up the known densities around a direction of cross-section i. n
// is their number.
func denseAround(dense [][rays]float64, i, ray int) (sum, n float64) {
	for k := max(0, i-denseSections); k <= min(len(dense)-1, i+denseSections); k++ {
		for d := -denseRays; d <= denseRays; d++ {
			if value := dense[k][(ray+d+rays)%rays]; !math.IsNaN(value) {
				sum, n = sum+value, n+1
			}
		}
	}
	return sum, n
}

// run is the largest number of neighbouring directions for which holds is true,
// as a part of the circumference. A single miss does not end it.
func run(holds func(ray int) bool) float64 {
	best, length, missed := 0, 0, 0
	for i := range 2 * rays {
		switch {
		case holds(i % rays):
			length, missed = length+1+missed, 0
		case missed == 0 && length > 0:
			missed = 1
		default:
			length, missed = 0, 0
		}
		best = max(best, length)
	}
	return float64(min(best, rays)) / rays
}

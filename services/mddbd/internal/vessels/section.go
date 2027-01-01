package vessels

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

const (
	rays = 24
	// raySamples a ray may have at most, sampleMm apart.
	sampleMm = 0.3
	// calciumSamples is how many samples farther out the peak of calcium lies.
	calciumSamples = 7
	// feretAngles is the number of directions the largest and the smallest
	// diameter are looked for in.
	feretAngles = 12
)

// section is a cross-section of a lumen at right angles to its line.
type section struct {
	at, along Vec
	u, v      Vec
	// grid is the radius the line of cells gives.
	grid  float64
	radii [rays]float64
	seen  [rays]bool
	// calcium: the edge in this direction is calcium in the wall.
	calcium [rays]bool
	lumen   float64
	clear   float64
	// equivalent, longest and shortest are diameters in mm.
	equivalent, longest, shortest float64
	// atWall and atPeak are how much the diameter changes with the density of the
	// edge and with that of the blood.
	atWall, atPeak float64
	middle         Vec
}

var rayDirections = func() (d [rays][2]float64) {
	for i := range d {
		d[i][1], d[i][0] = math.Sincos(2 * math.Pi * float64(i) / rays)
	}
	return d
}()

// scale is what a system is measured with.
type scale struct {
	// blood is the density of a wide vessel, level the lowest of a cell of blood,
	// calcium that from which on it is calcium.
	blood, level, calcium float64
	soft                  float64
}

// measure traces the edge of the lumen around a place.
func (w *work) measure(at, along Vec, grid float64, s *scale, inside []bool, blocked []uint8) section {
	c := section{at: at, along: along, grid: grid}
	c.u, c.v = axes(along)
	c.lumen = w.lumenAt(&c, s)
	own, wide := (c.lumen+s.soft)/2, (max(c.lumen, s.blood)+s.soft)/2
	low := (c.lumen + fatOutside) / 2
	var narrow, outer [rays]float64
	profile := make([]float64, int((2.2*grid+7)/sampleMm))
	for i, d := range rayDirections {
		way := trunk.Along(trunk.Along(Vec{}, c.u, d[0]), c.v, d[1])
		n, start := 0, 0
		for ; n < len(profile); n++ {
			p := trunk.Along(at, way, float64(n)*sampleMm)
			hu, ok := w.field.At(p)
			cell := w.lattice.at(p)
			if !ok || cell < 0 || blocked[cell] != free {
				break
			}
			profile[n] = hu
			if inside[cell] && start == n-1 {
				start = n
			}
		}
		c.radii[i], c.seen[i], c.calcium[i] = edge(profile[:n], start, own, s.calcium)
		narrow[i], _, _ = edge(profile[:n], start, wide, s.calcium)
		outer[i], _, _ = edge(profile[:n], start, low, s.calcium)
	}
	c.complete(&narrow, &outer)
	return c
}

// fatOutside is the density of fat, which lies around most vessels.
const fatOutside = -100

// lumenAt is the density of the blood in a cross-section. In a thin vessel that
// is its middle.
func (w *work) lumenAt(c *section, s *scale) float64 {
	var values []float64
	for ring := range 3 {
		r := 0.3 * float64(ring) * c.grid
		for i := 0; i < rays; i += 3 {
			d := rayDirections[i]
			if hu, ok := w.field.At(trunk.Along(trunk.Along(c.at, c.u, r*d[0]), c.v, r*d[1])); ok && hu < s.calcium {
				values = append(values, hu)
			}
		}
	}
	return max(quantile(values, 0.6), s.soft+10)
}

// edge is where a ray leaves the lumen: the first place from start on where the
// density falls below a level, or rises to calcium. seen is false when it does
// neither before the ray ends.
func edge(profile []float64, start int, level, calcium float64) (r float64, seen, isCalcium bool) {
	back := start
	for back > 0 && back < len(profile) && profile[back] < level {
		back--
	}
	for n := max(1, back); n < len(profile); n++ {
		v, before := profile[n], profile[n-1]
		switch {
		case v < level:
			return sampleMm * (float64(n-1) + max(0, min(1, (before-level)/max(before-v, 1)))), true, false
		case v > calcium:
			return sampleMm * float64(calciumEdge(profile, n, level)), true, true
		}
	}
	return sampleMm * float64(max(0, len(profile)-1)), false, false
}

// calciumEdge is the sample at the edge of the calcium that shows at sample n. It
// lies halfway up to the highest value of the calcium.
func calciumEdge(profile []float64, n int, level float64) int {
	peak := profile[n]
	for k := n; k < min(len(profile), n+calciumSamples); k++ {
		peak = max(peak, profile[k])
	}
	half, k := (level+peak)/2, n
	for k > 1 && profile[k-1] > half {
		k--
	}
	for k < len(profile)-1 && profile[k] < half {
		k++
	}
	return k
}

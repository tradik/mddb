package novelty

import "math"

// The numbers of a vector, all of the part of the cube that lies in the
// structure. Fixed units bring them to about the same size.
//
//	0-3    10, 50 and 90 % of the values, and their spread, in units of 15 HU
//	4-11   part of the values in eight steps of density
//	12-13  mean and largest slope of the density, 5 HU/mm
//	14-16  share of the slope along the three axes
//	17-18  roughness finer and coarser than 6 mm, 10 HU
//	19     density of the core against the rest of the cube, 15 HU
//	20     part of the cube in the structure
//	21     depth below the surface, 20 mm
//	22-24  place in the structure, from -1 to 1 along each axis
//	25     slope at the border of the core
const (
	densityHU   = 15
	slopeHU     = 5
	roughnessHU = 10
	depthMm     = 20
	// placeWeight keeps the place from outweighing what is seen there.
	placeWeight = 0.5
	atPlace     = 22
)

// histogramSteps are the borders of the steps in HU from the median.
var histogramSteps = [7]float32{-40, -20, -10, 0, 10, 20, 40}

// vector describes the cube that starts at a cell; ok is false when too little
// of it lies in the structure.
func (l *lattice) vector(x0, y0, z0 int) (v [Dims]float32, ok bool) {
	var values, slopes, smooth []float32
	var share [3]float64
	var fine, core, rest, deep, edge sum
	var place [3]float64
	for z := z0; z < z0+cubeCells; z++ {
		for y := y0; y < y0+cubeCells; y++ {
			for x := x0; x < x0+cubeCells; x++ {
				c := l.grid.Index(x, y, z)
				if !l.inside[c] {
					continue
				}
				value := l.value[c]
				values, smooth = append(values, value), append(smooth, l.smooth[c])
				fine.add(math.Abs(float64(value - l.smooth[c])))
				deep.add(math.Sqrt(float64(l.depth[c])))
				for a, at := range [3]int{x, y, z} {
					place[a] += float64(at)
				}
				g := l.slope(x, y, z)
				size := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2])
				slopes = append(slopes, float32(size))
				for a := range 3 {
					share[a] += math.Abs(g[a])
				}
				switch ring := l.ring(x-x0, y-y0, z-z0); {
				case ring < cubeCells/4:
					core.add(float64(l.smooth[c]))
				case ring < cubeCells/4+1:
					edge.add(size)
					rest.add(float64(l.smooth[c]))
				default:
					rest.add(float64(l.smooth[c]))
				}
			}
		}
	}
	const all = cubeCells * cubeCells * cubeCells
	n := float64(len(values))
	if n < leastInside*all {
		return v, false
	}
	low, middle, high := quantile(values, 0.1), quantile(values, 0.5), quantile(values, 0.9)
	v[0], v[1], v[2], v[3] = low/densityHU, middle/densityHU, high/densityHU, (high-low)/densityHU
	for _, value := range values {
		step := 0
		for step < len(histogramSteps) && value >= histogramSteps[step] {
			step++
		}
		v[4+step] += float32(1 / n)
	}
	var meanSlope sum
	for _, g := range slopes {
		meanSlope.add(float64(g))
	}
	v[12], v[13] = float32(meanSlope.mean()/slopeHU), quantile(slopes, 0.98)/slopeHU
	for a := range 3 {
		v[14+a] = float32(share[a] / max(1e-6, share[0]+share[1]+share[2]))
		v[atPlace+a] = float32(placeWeight * 2 * (place[a]/n - l.middle[a]) / l.extent[a])
	}
	v[17] = float32(fine.mean() / roughnessHU)
	v[18] = (quantile(smooth, 0.9) - quantile(smooth, 0.1)) / roughnessHU
	v[19] = float32((core.mean() - rest.mean()) / densityHU)
	v[20] = float32(n / all)
	v[21] = float32(min(2, deep.mean()/depthMm))
	v[25] = float32(edge.mean() / slopeHU)
	return v, true
}

// ring is the number of the shell of the cube a cell lies in, from its middle.
func (*lattice) ring(x, y, z int) int {
	most := 0
	for _, at := range [3]int{x, y, z} {
		most = max(most, max(at-cubeCells/2, cubeCells/2-1-at))
	}
	return most
}

// slope is the change of the smooth density in HU/mm along the axes, between
// cells of the structure.
func (l *lattice) slope(x, y, z int) (g [3]float64) {
	at := [3]int{x, y, z}
	count := [3]int{l.grid.NX, l.grid.NY, l.grid.NZ}
	here := l.grid.Index(x, y, z)
	for a := range 3 {
		before, after := at, at
		before[a], after[a] = max(0, at[a]-1), min(count[a]-1, at[a]+1)
		i, j := l.grid.Index(before[0], before[1], before[2]), l.grid.Index(after[0], after[1], after[2])
		if !l.inside[i] {
			i, before = here, at
		}
		if !l.inside[j] {
			j, after = here, at
		}
		if steps := after[a] - before[a]; steps > 0 {
			g[a] = float64(l.smooth[j]-l.smooth[i]) / float64(steps*cellMm)
		}
	}
	return g
}

// sum is a running mean.
type sum struct{ total, n float64 }

func (s *sum) add(v float64) { s.total, s.n = s.total+v, s.n+1 }

func (s *sum) mean() float64 { return s.total / max(1, s.n) }

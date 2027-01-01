package bowel

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

const (
	// sectionMm is the distance of the cross-sections along a segment.
	sectionMm = 5.0
	// pixelMm is about the side of the elements of a cross-section.
	pixelMm = 1.0
	// reachPart and reachMm are how far a cross-section goes from its middle, as a
	// part of the radius of the lumen there. Beyond lies another loop.
	reachPart, reachMm = 3.0, 10.0
	mostReachMm        = 75
	// tangentMm is the length over which the direction of a segment is taken.
	tangentMm = 10
	// The lumen gets narrow over about its radius where the gas ends. endMm is over
	// which length the calibre there is taken, and endPart the part of it that is
	// left out.
	endMm, endPart = 30, 0.55
)

// section is a cross-section of the lumen, at right angles to the middle line.
type section struct {
	centre Vec
	// calibre is the diameter of a circle of the same area; widest and narrowest
	// are the largest and smallest extents.
	calibre, widest, narrowest float64
	// minus and plus are how far calibre moves with the threshold of gas.
	minus, plus float64
	// tilt is an angle by which the direction may be wrong, in radians.
	tilt float64
	// gasShare is the part of the area that is gas.
	gasShare float64
	// clipped: the lumen goes on beyond what was looked at.
	clipped bool
	// atEnd: the section lies where the lumen that can be seen ends.
	atEnd bool
}

// raster is the plane of a cross-section in pixels.
type raster struct {
	*scene
	centre, e1, e2 Vec
	pixel          float64
	// n is how many pixels it has to each side of the centre, side in all.
	n, side int
	values  []float64
	isGas   []bool
}

// where is the place of a pixel.
func (r *raster) where(i int) Vec {
	u, v := float64(i%r.side-r.n)*r.pixel, float64(i/r.side-r.n)*r.pixel
	return trunk.Along(trunk.Along(r.centre, r.e1, u), r.e2, v)
}

// look reads a pixel, and reports whether it lies in the lumen.
func (r *raster) look(i int) bool {
	p := r.where(i)
	r.values[i], _ = r.At(p)
	what := r.is(p)
	r.isGas[i] = r.values[i] < gasHu && what != outside && what != lung
	return r.isGas[i] || what > gas
}

// start is the pixel of the lumen closest to the centre, -1 without one. The middle
// of a bent or half-filled lumen can lie just outside it.
func (r *raster) start(radius float64) int {
	start, best := -1, math.Inf(1)
	near := min(int(radius/r.pixel)+1, r.n)
	for dv := -near; dv <= near; dv++ {
		for du := -near; du <= near; du++ {
			i := (dv+r.n)*r.side + du + r.n
			if d := math.Hypot(float64(du), float64(dv)); d < best && r.look(i) {
				best, start = d, i
			}
		}
	}
	return start
}

// flood is the lumen that hangs together in a cross-section.
type flood struct {
	pixels []int
	// inner and outer are the pixels another threshold of gas takes away or adds.
	inner, outer, gasCount int
	sum                    [2]float64
	clipped                bool
}

// count adds a pixel of the lumen to the sums.
func (f *flood) count(r *raster, i int) {
	f.sum[0], f.sum[1] = f.sum[0]+float64(i%r.side-r.n), f.sum[1]+float64(i/r.side-r.n)
	if !r.isGas[i] {
		return
	}
	f.gasCount++
	if r.values[i] >= gasHu-edgeSpreadHu {
		f.inner++
	}
}

// flood follows the lumen from a pixel.
func (r *raster) flood(start int) *flood {
	f := &flood{pixels: []int{start}}
	seen := make([]bool, r.side*r.side)
	seen[start] = true
	for next := 0; next < len(f.pixels); next++ {
		i := f.pixels[next]
		f.count(r, i)
		if math.Hypot(float64(i%r.side-r.n), float64(i/r.side-r.n)) >= float64(r.n) {
			f.clipped = true
			continue
		}
		for _, j := range [4]int{i - 1, i + 1, i - r.side, i + r.side} {
			if seen[j] {
				continue
			}
			seen[j] = true
			if r.look(j) {
				f.pixels = append(f.pixels, j)
			} else if r.values[j] < gasHu+edgeSpreadHu {
				f.outer++
			}
		}
	}
	return f
}

// sectionAt measures the lumen around a place. ok is false when the place is not
// in the lumen.
func (c *scene) sectionAt(centre, along Vec, radius float64) (s section, ok bool) {
	e1, e2 := across(along)
	pixel := max(pixelMm, c.voxelMm)
	reach := min(mostReachMm, reachPart*radius+reachMm)
	n := int(reach / pixel)
	side := 2*n + 1
	r := &raster{scene: c, centre: centre, e1: e1, e2: e2, pixel: pixel, n: n, side: side, values: make([]float64, side*side), isGas: make([]bool, side*side)}
	start := r.start(radius)
	if start < 0 {
		return s, false
	}
	f := r.flood(start)
	diameter := func(count int) float64 { return 2 * math.Sqrt(float64(count)*pixel*pixel/math.Pi) }
	area := len(f.pixels)
	s.clipped = f.clipped
	s.calibre = diameter(area)
	s.minus, s.plus = s.calibre-diameter(area-min(f.inner, area-1)), diameter(area+f.outer)-s.calibre
	s.gasShare = float64(f.gasCount) / float64(area)
	s.centre = trunk.Along(trunk.Along(centre, e1, f.sum[0]/float64(area)*pixel), e2, f.sum[1]/float64(area)*pixel)
	s.widest, s.narrowest = extents(f.pixels, side, pixel)
	return s, true
}

// extents are the largest and the smallest size of a set of pixels over all
// directions.
func extents(pixels []int, side int, pixel float64) (widest, narrowest float64) {
	const directions = 18
	narrowest = math.Inf(1)
	for d := range directions {
		sin, cos := math.Sincos(math.Pi * float64(d) / directions)
		low, high := math.Inf(1), math.Inf(-1)
		for _, i := range pixels {
			at := float64(i%side)*cos + float64(i/side)*sin
			low, high = min(low, at), max(high, at)
		}
		size := (high - low + 1) * pixel
		widest, narrowest = max(widest, size), min(narrowest, size)
	}
	return widest, narrowest
}

// direction is that of a line at a place, over some mm.
func direction(line []Vec, k int, mm float64) Vec {
	from, to := k, k
	for from > 0 && distance(line[from], line[k]) < mm {
		from--
	}
	for to < len(line)-1 && distance(line[to], line[k]) < mm {
		to++
	}
	return unit(trunk.Minus(line[to], line[from]))
}

// sections measures the lumen along a line. The middle line is moved into the
// middle of the first sections, and the lumen measured again along it.
func (c *scene) sections(line []Vec, radius func(Vec) float64) (centres []Vec, out []section) {
	centres = smoothed(line, tangentMm, sectionMm)
	for k, p := range centres {
		if s, ok := c.sectionAt(p, direction(centres, k, tangentMm), radius(p)); ok && !s.clipped {
			centres[k] = trunk.Along(p, trunk.Minus(s.centre, p), 0.5)
		}
	}
	// The second time spaces them evenly again.
	centres = smoothed(smoothed(centres, tangentMm, sectionMm), 0, sectionMm)
	at := lengths(centres)
	for k, p := range centres {
		d := direction(centres, k, tangentMm)
		s, ok := c.sectionAt(p, d, radius(p))
		if !ok {
			s = section{centre: p, clipped: true}
		}
		s.centre = p
		s.tilt = math.Acos(max(-1, min(1, math.Abs(trunk.Dot(d, direction(centres, k, 2*tangentMm))))))
		out = append(out, s)
	}
	total := at[len(at)-1]
	first, last := 0.0, 0.0
	for k := range out {
		if at[k] <= endMm {
			first = max(first, out[k].calibre)
		}
		if total-at[k] <= endMm {
			last = max(last, out[k].calibre)
		}
	}
	for k := range out {
		out[k].atEnd = at[k] < endPart*first || total-at[k] < endPart*last
	}
	return centres, out
}

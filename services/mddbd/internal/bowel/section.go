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

// sectionAt measures the lumen around a place. ok is false when the place is not
// in the lumen.
func (c *scene) sectionAt(centre, along Vec, radius float64) (s section, ok bool) {
	e1, e2 := across(along)
	pixel := max(pixelMm, c.voxelMm)
	reach := min(mostReachMm, reachPart*radius+reachMm)
	n := int(reach / pixel)
	side := 2*n + 1
	where := func(i int) Vec {
		u, v := float64(i%side-n)*pixel, float64(i/side-n)*pixel
		return trunk.Along(trunk.Along(centre, e1, u), e2, v)
	}
	seen := make([]bool, side*side)
	start := -1
	best := math.Inf(1)
	values := make([]float64, side*side)
	isGas := make([]bool, side*side)
	lumen := func(i int) bool {
		p := where(i)
		values[i], _ = c.At(p)
		what := c.is(p)
		isGas[i] = values[i] < gasHu && what != outside && what != lung
		return isGas[i] || what > gas
	}
	// The middle of a bent or half-filled lumen can lie just outside it.
	near := int(radius/pixel) + 1
	for dv := -min(near, n); dv <= min(near, n); dv++ {
		for du := -min(near, n); du <= min(near, n); du++ {
			if d := math.Hypot(float64(du), float64(dv)); d < best && lumen((dv+n)*side+du+n) {
				best, start = d, (dv+n)*side+du+n
			}
		}
	}
	if start < 0 {
		return s, false
	}
	seen[start] = true
	queue := []int{start}
	inner, outer, gasCount := 0, 0, 0
	var sum [2]float64
	for next := 0; next < len(queue); next++ {
		i := queue[next]
		x, y := i%side, i/side
		sum[0], sum[1] = sum[0]+float64(x-n), sum[1]+float64(y-n)
		if isGas[i] {
			gasCount++
			if values[i] >= gasHu-edgeSpreadHu {
				inner++
			}
		}
		if math.Hypot(float64(x-n), float64(y-n)) >= float64(n) {
			s.clipped = true
			continue
		}
		for _, j := range [4]int{i - 1, i + 1, i - side, i + side} {
			if seen[j] {
				continue
			}
			seen[j] = true
			if lumen(j) {
				queue = append(queue, j)
			} else if values[j] < gasHu+edgeSpreadHu {
				outer++
			}
		}
	}
	diameter := func(count int) float64 { return 2 * math.Sqrt(float64(count)*pixel*pixel/math.Pi) }
	area := len(queue)
	s.calibre = diameter(area)
	s.minus, s.plus = s.calibre-diameter(area-min(inner, area-1)), diameter(area+outer)-s.calibre
	s.gasShare = float64(gasCount) / float64(area)
	s.centre = trunk.Along(trunk.Along(centre, e1, sum[0]/float64(area)*pixel), e2, sum[1]/float64(area)*pixel)
	s.widest, s.narrowest = extents(queue, side, pixel)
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

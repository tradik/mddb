package aorta

import "math"

// clear is the part of the outline where the wall shows.
func (o *outline) clear() float64 {
	n := 0
	for _, e := range o.edge {
		if e >= clearEdge {
			n++
		}
	}
	return float64(n) / rays
}

// polygon gives the corners of the outline in the frame of its cross-section.
func (o *outline) polygon() (out [rays][2]float64) {
	for i, r := range o.radii {
		out[i] = [2]float64{r * rayDirections[i][0], r * rayDirections[i][1]}
	}
	return out
}

// shape is what the outline measures: its area and the middle of it, and the
// largest and the smallest distance of two parallel lines that enclose it.
type shape struct {
	area, x, y, longest, shortest float64
}

func (o *outline) shape() shape {
	points := o.polygon()
	s := shape{shortest: math.Inf(1)}
	for i, a := range points {
		b := points[(i+1)%rays]
		c := a[0]*b[1] - a[1]*b[0]
		s.area += c / 2
		s.x, s.y = s.x+c*(a[0]+b[0])/6, s.y+c*(a[1]+b[1])/6
	}
	s.x, s.y = s.x/s.area, s.y/s.area
	for _, d := range rayDirections[:rays/2] {
		low, high := math.Inf(1), math.Inf(-1)
		for _, p := range points {
			v := p[0]*d[0] + p[1]*d[1]
			low, high = min(low, v), max(high, v)
		}
		s.longest, s.shortest = max(s.longest, high-low), min(s.shortest, high-low)
	}
	return s
}

// equivalent is the diameter of the circle with the same area.
func (s *shape) equivalent() float64 { return 2 * math.Sqrt(s.area/math.Pi) }

// radiusAt is the distance of the outline from the middle in the direction of a
// point.
func (o *outline) radiusAt(u, v float64) float64 {
	turn := math.Atan2(v, u) / (2 * math.Pi) * rays
	if turn < 0 {
		turn += rays
	}
	i := int(turn)
	t := turn - float64(i)
	return o.radii[i%rays]*(1-t) + o.radii[(i+1)%rays]*t
}

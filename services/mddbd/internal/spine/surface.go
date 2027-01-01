package spine

import "math"

// surface is an endplate as height over a frame. An endplate is hollow, so
// between its points the plane alone would be off by a few millimetres.
type surface struct {
	flat plane
	// off is the height above the plane in cells of surfaceCell.
	off [surfaceSide * surfaceSide]float64
}

const (
	surfaceCell = 2.0
	surfaceHalf = 22 // cells to each side
	surfaceSide = 2*surfaceHalf + 1
)

// newSurface makes the surface of an endplate with the half axes a and b.
func newSurface(points []point, a, b float64) *surface {
	s := &surface{}
	s.flat, _, _ = fitRim(points, a, b)
	var near [surfaceSide * surfaceSide][]float64
	for _, p := range points {
		i, j := int(math.Round(p.u/surfaceCell))+surfaceHalf, int(math.Round(p.v/surfaceCell))+surfaceHalf
		if i >= 0 && i < surfaceSide && j >= 0 && j < surfaceSide {
			near[j*surfaceSide+i] = append(near[j*surfaceSide+i], p.h-s.flat.at(p.u, p.v))
		}
	}
	known := [surfaceSide * surfaceSide]bool{}
	for i, values := range near {
		if known[i] = len(values) > 0; known[i] {
			s.off[i] = median(values)
		}
	}
	s.spread(known)
	s.smooth()
	return s
}

// smooth takes the median of 5×5 cells. Where an endplate is thin the search for
// its edge can run into the body at a single place.
func (s *surface) smooth() {
	const reach = 2
	before := s.off
	var near []float64
	for i := range s.off {
		near = near[:0]
		for y := max(0, i/surfaceSide-reach); y <= min(surfaceSide-1, i/surfaceSide+reach); y++ {
			row := before[y*surfaceSide : (y+1)*surfaceSide]
			near = append(near, row[max(0, i%surfaceSide-reach):min(surfaceSide, i%surfaceSide+reach+1)]...)
		}
		s.off[i] = median(near)
	}
}

// surfaces are the endplates over the frame of the disc.
func (d *disc) surfaces() (top, bottom *surface) {
	return newSurface(d.above.local(d.frame), d.width/2, d.depth/2), newSurface(d.below.local(d.frame), d.width/2, d.depth/2)
}

// spread gives the cells without points the mean of their neighbours, from the
// known ones outwards.
func (s *surface) spread(known [surfaceSide * surfaceSide]bool) {
	for range surfaceSide {
		before := known
		for i := range s.off {
			if before[i] {
				continue
			}
			if mean, ok := s.meanBeside(&before, i); ok {
				s.off[i], known[i] = mean, true
			}
		}
	}
}

// meanBeside is the mean of the known cells around one, ok false without any.
func (s *surface) meanBeside(known *[surfaceSide * surfaceSide]bool, i int) (mean float64, ok bool) {
	var sum, n float64
	for dj := -1; dj <= 1; dj++ {
		for di := -1; di <= 1; di++ {
			x, y := i%surfaceSide+di, i/surfaceSide+dj
			if x >= 0 && x < surfaceSide && y >= 0 && y < surfaceSide && known[y*surfaceSide+x] {
				sum, n = sum+s.off[y*surfaceSide+x], n+1
			}
		}
	}
	return sum / n, n > 0
}

func (s *surface) at(u, v float64) float64 {
	x := clamped(u/surfaceCell+surfaceHalf, 0, surfaceSide-1.001)
	y := clamped(v/surfaceCell+surfaceHalf, 0, surfaceSide-1.001)
	i, j := int(x), int(y)
	x, y = x-float64(i), y-float64(j)
	at := j*surfaceSide + i
	low := s.off[at]*(1-x) + s.off[at+1]*x
	high := s.off[at+surfaceSide]*(1-x) + s.off[at+surfaceSide+1]*x
	return s.flat.at(u, v) + low*(1-y) + high*y
}

// Where heights are measured, as parts of the depth from the edge inwards and,
// to the sides, of the width.
const (
	edgeOuter = 0.07
	edgeInner = 0.20
	coreHalf  = 0.10
	stripHalf = 0.20
)

// heights are the distances between two surfaces of a body or disc that reaches
// from back to front and is width wide.
func heights(top, bottom *surface, back, front, width float64) Heights {
	depth, middle := front+back, (front-back)/2
	between := func(from, to float64) float64 {
		var all []float64
		for v := from; v <= to; v++ {
			for u := -stripHalf * width; u <= stripHalf*width; u++ {
				all = append(all, top.at(u, v)-bottom.at(u, v))
			}
		}
		return median(all)
	}
	return Heights{
		AnteriorMm:  between(front-edgeInner*depth, front-edgeOuter*depth),
		MiddleMm:    between(middle-coreHalf*depth, middle+coreHalf*depth),
		PosteriorMm: between(edgeOuter*depth-back, edgeInner*depth-back),
	}
}

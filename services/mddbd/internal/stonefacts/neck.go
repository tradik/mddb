package stonefacts

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// outlet is where the ureter begins: the first place not much wider than the
// farther half of it.
func (l *lumen) outlet(ureter []int) int {
	var narrow []float64
	for _, i := range ureter[len(ureter)/2:] {
		narrow = append(narrow, l.radius[i])
	}
	slices.Sort(narrow)
	limit := max(1.5*narrow[len(narrow)/2], l.geometry.Largest())
	return max(1, slices.IndexFunc(ureter, func(i int) bool { return l.radius[i] <= limit }))
}

// neck measures the narrow part and the angle.
func (l *lumen) neck(c *Collecting, way, ureter []int, step float64) {
	pelvis := way[len(way)-1]
	// Within its own radius the pelvis is not yet the neck.
	end := slices.IndexFunc(way, func(i int) bool {
		return trunk.Length(trunk.Minus(l.place(i), l.place(pelvis))) < l.radius[pelvis]
	})
	narrowest := 0
	for at := range max(0, end) {
		if l.radius[way[at]] < l.radius[way[narrowest]] {
			narrowest = at
		}
	}
	calyx := 0
	for at := range narrowest {
		if l.radius[way[at]] > l.radius[way[calyx]] {
			calyx = at
		}
	}
	limit := neckWider * l.radius[way[narrowest]]
	if narrowest == 0 || l.radius[way[calyx]] <= limit || l.radius[pelvis] <= limit {
		c.NeckReason = ReasonNoNeck
		return
	}
	from, to := narrowest, narrowest
	for from > 0 && l.radius[way[from-1]] <= limit {
		from--
	}
	for to < end-1 && l.radius[way[to+1]] <= limit {
		to++
	}
	c.Neck = l.line(way[from : to+1])
	width := measured.New(2*l.widest(way[narrowest]), 1, measured.Even(basisVoxel, step)).NotBelow(0)
	length := measured.New(lengthOf(c.Neck), 0, measured.Even(basisVoxel, 2*step)).NotBelow(0)
	c.NeckWidthMm, c.NeckLengthMm = &width, &length

	far := 0
	for far < len(ureter)-1 && trunk.Length(trunk.Minus(l.place(ureter[far]), l.place(pelvis))) < axisMm {
		far++
	}
	c.Calyx = &[2]Vec{l.place(way[to]), l.place(way[calyx])}
	c.Ureter = &[2]Vec{l.place(pelvis), l.place(ureter[far])}
	a, b := trunk.Minus(c.Calyx[1], c.Calyx[0]), trunk.Minus(c.Ureter[1], c.Ureter[0])
	degrees := func(rad float64) float64 { return rad * 180 / math.Pi }
	cosine := trunk.Dot(a, b) / (trunk.Length(a) * trunk.Length(b))
	angle := measured.New(degrees(math.Acos(max(-1, min(1, cosine)))), 0,
		measured.Even("a voxel at the ends of the axis of the calyx", degrees(math.Atan(step/trunk.Length(a)))),
		measured.Even("a voxel at the ends of the axis of the ureter", degrees(math.Atan(step/trunk.Length(b))))).NotBelow(0)
	c.AngleDegrees = &angle
}

// widest is the distance from the wall at a cell or one beside it, as the cells
// of a path lie up to half a cell off the middle.
func (l *lumen) widest(at int) float64 {
	out := l.radius[at]
	x, y, z := l.grid.Place(at)
	for i, r := range l.radius {
		x1, y1, z1 := l.grid.Place(i)
		if max(x1-x, x-x1, y1-y, y-y1, z1-z, z-z1) <= 1 {
			out = max(out, r)
		}
	}
	return out
}

// line is a path as places some mm apart, both ends included.
func (l *lumen) line(path []int) []Vec {
	out := []Vec{l.place(path[0])}
	for _, i := range path[1:] {
		if p := l.place(i); trunk.Length(trunk.Minus(p, out[len(out)-1])) >= pathEvery {
			out = append(out, p)
		}
	}
	if last := l.place(path[len(path)-1]); last != out[len(out)-1] {
		out = append(out, last)
	}
	return out
}

func lengthOf(line []Vec) float64 {
	sum := 0.0
	for i := 1; i < len(line); i++ {
		sum += trunk.Length(trunk.Minus(line[i], line[i-1]))
	}
	return sum
}

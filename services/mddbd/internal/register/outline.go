package register

import (
	"cmp"
	"context"
	"math"
	"slices"
)

// Outline compares two outlines after a Fit. Volumes are those with the hollows
// filled.
type Outline struct {
	// Dice is the part the two have in common: 1 for the same outline.
	Dice float64 `json:"dice"`
	// Grown and Shrunk are what the newer outline has beyond the other, and
	// what it lacks.
	Grown  Change `json:"grown"`
	Shrunk Change `json:"shrunk"`
}

// Change is a difference to one side.
type Change struct {
	VolumeMl float64 `json:"volumeMl"`
	// MaxMm is how far the outline moved at most.
	MaxMm float64 `json:"maxMm"`
	// Places are the connected parts that reach at least changeMm, largest
	// first.
	Places []Place `json:"places"`
}

// Place is one part of a change; Centre is in the frame of the reference.
type Place struct {
	Centre   Vec     `json:"centreMm"`
	VolumeMl float64 `json:"volumeMl"`
	MaxMm    float64 `json:"maxMm"`
}

const (
	// changeMm is the movement of an outline that is mentioned. Less is within
	// what two scans of the same organ differ by.
	changeMm  = 4
	maxPlaces = 5
)

// CompareOutlines compares an organ with that of the reference after moving it
// there. Heights that one of the scans does not show are left out.
func CompareOutlines(ctx context.Context, reference, moving *Shape, fit Fit) (Outline, error) {
	g := &reference.grid
	back := fit.ToReference.Inverse()
	grown, shrunk := make([]bool, g.Count()), make([]bool, g.Count())
	moved := make([]float32, g.Count())
	var common, before, after float64
	for i, was := range reference.set {
		if i%g.NX == 0 && ctx.Err() != nil {
			return Outline{}, ctx.Err()
		}
		p := reference.place(g.Place(i))
		q := back.Apply(p)
		if !reference.visible(p) || !moving.visible(q) {
			continue
		}
		depth, _ := moving.at(q)
		is := depth < 0
		switch {
		case was && is:
			common++
		case is:
			grown[i], moved[i] = true, reference.depth[i]
		case was:
			shrunk[i], moved[i] = true, float32(depth)
		}
		if was {
			before++
		}
		if is {
			after++
		}
	}
	o := Outline{Grown: reference.change(grown, moved), Shrunk: reference.change(shrunk, moved)}
	o.Dice = rounded(2*common/max(1, before+after), 3)
	return o, nil
}

// change describes a set of cells; moved is how far the outline moved in each.
func (s *Shape) change(set []bool, moved []float32) Change {
	c := Change{Places: []Place{}}
	for _, part := range s.grid.Components(set, 1) {
		p := Place{VolumeMl: float64(len(part)) * s.grid.CellVolume() / 1000}
		for _, cell := range part {
			p.MaxMm = max(p.MaxMm, float64(moved[cell]))
			p.Centre = add(p.Centre, scaled(s.place(s.grid.Place(int(cell))), 1/float64(len(part))))
		}
		c.VolumeMl += p.VolumeMl
		c.MaxMm = max(c.MaxMm, p.MaxMm)
		if p.MaxMm >= changeMm {
			c.Places = append(c.Places, p)
		}
	}
	slices.SortStableFunc(c.Places, func(a, b Place) int { return cmp.Compare(b.VolumeMl, a.VolumeMl) })
	c.Places = c.Places[:min(len(c.Places), maxPlaces)]
	for i := range c.Places {
		p := &c.Places[i]
		p.VolumeMl, p.MaxMm = rounded(p.VolumeMl, 2), rounded(p.MaxMm, 1)
		for a := range p.Centre {
			p.Centre[a] = rounded(p.Centre[a], 1)
		}
	}
	c.VolumeMl, c.MaxMm = rounded(c.VolumeMl, 2), rounded(c.MaxMm, 1)
	return c
}

func rounded(v float64, digits int) float64 {
	by := math.Pow10(digits)
	return math.Round(v*by) / by
}

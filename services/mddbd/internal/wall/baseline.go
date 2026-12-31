package wall

import (
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
)

// rays is the number of directions around the patient. Ray 0 runs to the front,
// and the numbers rise to the left side of the patient.
const rays = 720

// direction is that of a ray, across the patient.
func direction(ray int) (x, y float64) {
	sin, cos := math.Sincos(2 * math.Pi * float64(ray) / rays)
	return sin, -cos
}

// circle is a number of every ray of a plane.
type circle [rays]float64

// baseline is the course the outer side of the muscles is expected to take, with
// gaps bridged and what sticks out cut off, on the planes of the survey.
type baseline struct {
	*trunk.Planes
	centre [][2]float64
	// outer is the expected radius of the layer, and skin that of the skin.
	outer, skin []circle
	// valid are the planes with a trunk in one part.
	valid []bool
}

const (
	// skinDeep is how deep the skin and its blurred edge reach.
	skinDeep = 4
	// strandMm is half the thickness up to which something is a strand, a vessel or
	// a membrane.
	strandMm = 2.5
	// besideMm is how far from a thicker part a thin one belongs to the layer.
	besideMm = 5
	// leastPartCm2 is the least area of a part of the layer that is thicker.
	leastPartCm2 = 3
	// nearInside and nearOutside are how far a radius may lie from its surroundings
	// to count as the layer. The rim of a protrusion rises from the layer.
	nearInside, nearOutside = 9, 5
)

// newBaseline finds the expected course of the layer.
func newBaseline(ctx context.Context, p *trunk.Planes, t tones) (*baseline, error) {
	n := p.Grid.NZ
	b := &baseline{Planes: p, centre: make([][2]float64, n), outer: make([]circle, n), skin: make([]circle, n), valid: make([]bool, n)}
	b.centres()
	raw := make([]circle, n)
	err := p.Each(ctx, func(z int) {
		if b.valid[z] {
			b.measure(z, t, &raw[z])
		}
	})
	if err != nil {
		return nil, err
	}
	own, rest := make([]circle, n), make([]circle, n)
	err = p.Each(ctx, func(z int) {
		if b.valid[z] {
			own[z] = fitted(&raw[z], &b.skin[z])
		}
	})
	if err != nil {
		return nil, err
	}
	err = p.Each(ctx, func(z int) {
		if !b.valid[z] {
			return
		}
		b.outer[z] = b.steady(own, z)
		for ray := range rays {
			rest[z][ray] = raw[z][ray] - b.outer[z][ray]
		}
	})
	if err != nil {
		return nil, err
	}
	usual := make([]circle, n)
	if err = p.Each(ctx, func(z int) {
		if b.valid[z] {
			usual[z] = b.surroundings(rest, z)
		}
	}); err != nil {
		return nil, err
	}
	err = p.Each(ctx, func(z int) {
		if b.valid[z] {
			for ray, v := range b.bridged(rest, usual, z) {
				b.outer[z][ray] = max(1, b.outer[z][ray]+v)
			}
		}
	})
	return b, err
}

// centres takes the middle of the body in every plane, smoothed from the feet to
// the head so that rays of planes above each other meet the same part.
func (b *baseline) centres() {
	own := make([][3]float64, b.Grid.NZ)
	size := b.Grid.NX * b.Grid.NY
	for z := range own {
		for i, in := range b.Grid.Layer(b.Body, z) {
			if in {
				x, y := b.Cell(i)
				own[z][0], own[z][1], own[z][2] = own[z][0]+x, own[z][1]+y, own[z][2]+1
			}
		}
		b.valid[z] = own[z][2] > float64(size)/50 && !b.Legs[z]
	}
	const reach = 4 // planes
	for z := range own {
		var sum [3]float64
		for near := max(0, z-reach); near < min(len(own), z+reach+1); near++ {
			if b.valid[near] {
				sum[0], sum[1], sum[2] = sum[0]+own[near][0], sum[1]+own[near][1], sum[2]+own[near][2]
			}
		}
		if b.valid[z] {
			b.centre[z] = [2]float64{sum[0] / sum[2], sum[1] / sum[2]}
		}
	}
}

// measure finds the outermost muscle or bone on every ray of a plane, 0 where
// there is none, and the skin.
func (b *baseline) measure(z int, t tones, raw *circle) {
	g := b.Layer()
	body, values := b.Grid.Layer(b.Body, z), b.LayerOf(z)
	// Thin parts of the layer fill a cell only in part, so they count from a lower
	// value on.
	set := make([]bool, len(body))
	low := t.at(layerPart)
	for i, d := range g.Distances(body, true) {
		set[i] = body[i] && d > skinDeep*skinDeep && float64(values[i]) >= low
	}
	thick := trunk.Open(&g, set, strandMm)
	// The flat muscles of the flank are thin and lie close to thicker ones. The
	// border of a sac is thin and leads away from them. The layer between the rectus
	// muscles is left out with it, and the course is drawn from side to side there.
	beside := g.Near(thick, besideMm)
	kept := make([]bool, len(set))
	least := int(leastPartCm2 * 100 / (g.Size[0] * g.Size[1]))
	for _, part := range g.Components(set, least) {
		solid := 0
		for _, i := range part {
			if thick[i] {
				solid++
			}
		}
		if solid < least { // a membrane or a vessel in the fat
			continue
		}
		for _, i := range part {
			kept[i] = beside[i]
		}
	}
	for ray := range rays {
		b.skin[z][ray] = b.outermost(&g, body, z, ray, math.Inf(1))
		raw[ray] = b.outermost(&g, kept, z, ray, b.skin[z][ray])
	}
}

// outermost is the radius at which a set ends on a ray, looked for from a radius
// inwards, 0 when it is not met.
func (b *baseline) outermost(g *cells.Grid, set []bool, z, ray int, from float64) float64 {
	dx, dy := direction(ray)
	step := g.Size[0] / 2
	cx, cy := b.centre[z][0]-b.First[0], b.centre[z][1]-b.First[1]
	r := math.Hypot(float64(g.NX)*g.Size[0], float64(g.NY)*g.Size[1])
	if from < r {
		r -= math.Floor((r-from)/step) * step
	}
	for ; r > 0; r -= step {
		x, y := int(math.Floor((cx+r*dx)/g.Size[0]+0.5)), int(math.Floor((cy+r*dy)/g.Size[1]+0.5))
		if x >= 0 && y >= 0 && x < g.NX && y < g.NY && set[g.Index(x, y, 0)] {
			return r + step/2
		}
	}
	return 0
}

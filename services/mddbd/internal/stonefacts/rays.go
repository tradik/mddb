package stonefacts

import (
	"context"
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// angles are those of the rays in degrees, from the side to the back.
var angles = [3]float64{0, 45, 90}

const (
	// turnedBy is how far a ray is turned to see how much depends on its angle.
	turnedBy = 5
	rayStep  = 0.5 // mm
	// reachMm is longer than any way through a trunk.
	reachMm = 600
	// planesMm is how much of the trunk to each side of the focus is read.
	planesMm = 5
	// outsideMm is how far a ray must stay outside to have left the body.
	outsideMm = 10
	// edgeMm is where around the outline of the trunk the skin is searched, and
	// skinHu the value at its surface.
	edgeMm, skinHu = 6, -500
	// cutNearMm is the distance from the border of the scanned field at which the
	// end of a ray is not taken for skin.
	cutNearMm = 8
	// leastBoneMm is the length from which bone counts as in the way.
	leastBoneMm = 2
	// spineMm is half the width of the spine with its processes.
	spineMm = 45
	// skinDeepMm is the depth of the skin, whose blurred edge looks like fat or gas.
	skinDeepMm = 3
)

// caster follows rays through the cross-section of a focus.
type caster struct {
	planes *trunk.Planes
	field  *trunk.Field
	focus  *segment.Mask
	kidney *segment.Mask
	from   Vec
	// sideways is 1 for the left side and -1 for the right.
	sideways float64
	middle   float64
	options  *Options
}

// newPlanes reads the trunk around the height of the focus.
func newPlanes(ctx context.Context, s spine.Series, g *trunk.Geometry, at Vec) (*trunk.Planes, error) {
	return trunk.NewPlanes(ctx, s, g, [2]float64{at[2] - planesMm, at[2] + planesMm})
}

// middleOf is the x of the middle of the trunk; ok is false without one.
func middleOf(p *trunk.Planes) (x float64, ok bool) {
	n := 0.0
	for i, in := range p.Body {
		if in {
			at, _ := p.Cell(i % (p.Grid.NX * p.Grid.NY))
			x, n = x+at, n+1
		}
	}
	return x / max(1, n), n > 0
}

// rayBox holds the part of the cross-section that rays to one side can reach.
func rayBox(p *trunk.Planes, from Vec, sideways float64) segment.Box {
	low, high := p.Ends()
	thick := p.Largest()
	lean := reachMm * math.Sin(turnedBy*math.Pi/180) // of the rays turned the other way
	a, b := Vec{from[0] - lean, from[1] - lean, from[2] - thick}, Vec{high[0], high[1], from[2] + thick}
	if sideways < 0 {
		a[0], b[0] = low[0], from[0]+lean
	}
	return p.Box(a, b)
}

func (c *caster) direction(degrees float64) Vec {
	r := degrees * math.Pi / 180
	return Vec{c.sideways * math.Cos(r), math.Sin(r), 0}
}

// skin is how far away the ray leaves the body. ok is false when that is the
// border of the scanned field.
func (c *caster) skin(d Vec) (mm float64, ok bool) {
	last := 0.0
	for t := 0.0; t < min(reachMm, last+outsideMm+rayStep); t += rayStep {
		if i, in := c.planes.At(trunk.Along(c.from, d, t)); in && c.planes.Body[i] {
			last = t
		}
	}
	at := trunk.Along(c.from, d, last)
	if c.planes.CutNear(at, cutNearMm) {
		return last, false
	}
	// The surface lies where the density falls through the middle, closest to the
	// outline found on cells.
	best, off := last, math.Inf(1)
	before, _ := c.field.At(trunk.Along(c.from, d, last-edgeMm))
	for t := last - edgeMm + rayStep; t <= last+edgeMm; t += rayStep {
		hu, _ := c.field.At(trunk.Along(c.from, d, t))
		if before > skinHu && hu <= skinHu {
			if at := t - rayStep*(skinHu-hu)/(before-hu); math.Abs(at-last) < off {
				best, off = at, math.Abs(at-last)
			}
		}
		before = hu
	}
	return best, true
}

// cast measures one ray and what it passes.
func (c *caster) cast(degrees float64, resolution func(Vec) float64) Ray {
	d := c.direction(degrees)
	r := Ray{AngleDegrees: degrees, From: c.from}
	length, ok := c.skin(d)
	r.Skin = trunk.Along(c.from, d, length)
	if !ok {
		r.Reason = ReasonSkinOutsideField
		return r
	}
	turn := measured.Source{Basis: basisAngle}
	for _, by := range [2]float64{-turnedBy, turnedBy} {
		other, _ := c.skin(c.direction(degrees + by))
		turn.Minus, turn.Plus = max(turn.Minus, length-other), max(turn.Plus, other-length)
	}
	v := measured.New(length, 0, measured.Even(basisEnds, resolution(d)*math.Sqrt2/2), turn)
	r.DistanceMm = &v
	c.passes(&r, d, length)
	return r
}

// passes adds up what the ray goes through.
func (c *caster) passes(r *Ray, d Vec, length float64) {
	steps := int(math.Ceil(length / rayStep))
	step := length / float64(steps)
	bone, longest, where := 0.0, 0.0, Vec{}
	for i := range steps {
		t := (float64(i) + 0.5) * step
		p := trunk.Along(c.from, d, t)
		hu, _ := c.field.At(p)
		isBone := false
		switch {
		case c.holds(c.focus, p):
			r.FocusMm += step
		case hu >= c.options.BoneHu && !c.holds(c.kidney, p):
			r.BoneMm += step
			isBone = true
		case c.options.FatHu.Holds(hu) && length-t > skinDeepMm:
			r.FatMm += step
		case hu < c.options.FatHu.Min && length-t > skinDeepMm:
			r.GasMm += step
		default:
			r.SoftTissueMm += step
		}
		if bone += step; !isBone {
			bone = 0
		}
		if bone > longest {
			longest, where = bone, p
		}
	}
	for _, mm := range []*float64{&r.FocusMm, &r.BoneMm, &r.FatMm, &r.GasMm, &r.SoftTissueMm} {
		*mm = measured.Rounded(*mm, 1)
	}
	if r.CrossesBone = longest >= leastBoneMm; r.CrossesBone {
		r.Bone = BoneOther
		if math.Abs(where[0]-c.middle) <= spineMm {
			r.Bone = BoneSpine
		}
	}
}

func (c *caster) holds(m *segment.Mask, p Vec) bool {
	if m == nil {
		return false
	}
	v := c.field.Voxel(p)
	return m.At(int(math.Round(v.Slice)), int(math.Round(v.Row)), int(math.Round(v.Column)))
}

// distance casts the three rays.
func (c *caster) distance(resolution func(Vec) float64) SkinDistance {
	var s SkinDistance
	sum, shortest, longest, missing := 0.0, math.Inf(1), 0.0, false
	for _, a := range angles {
		r := c.cast(a, resolution)
		s.Rays = append(s.Rays, r)
		if r.DistanceMm == nil {
			missing = true
			continue
		}
		mm := r.DistanceMm.Value
		sum, shortest, longest = sum+mm/float64(len(angles)), min(shortest, mm), max(longest, mm)
	}
	if missing {
		s.Reason = ReasonNotAllRays
		return s
	}
	spread := measured.Rounded(longest-shortest, 0)
	s.SpreadMm = &spread
	turn := measured.Source{Basis: basisAngle}
	for _, by := range [2]float64{-turnedBy, turnedBy} {
		other := 0.0
		for _, a := range angles {
			mm, _ := c.skin(c.direction(a + by))
			other += mm / float64(len(angles))
		}
		turn.Minus, turn.Plus = max(turn.Minus, sum-other), max(turn.Plus, other-sum)
	}
	v := measured.New(sum, 0, measured.Even(basisEnds, resolution(c.direction(45))*math.Sqrt2/2), turn)
	s.MeanMm = &v
	return s
}

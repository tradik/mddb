package spine

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
)

// block is a drawn vertebra, from its lower to its upper endplate, with the disc
// below it.
type block struct {
	name         string
	height, disc float64
	// frontLoss and middleLoss are mm the upper endplate is lower there.
	frontLoss, middleLoss float64
	// bend and lean turn the next vertebra against this one, in degrees, front
	// to back and to the side.
	bend, lean float64
	// slip is how far this vertebra, with all above it, lies farther to the front.
	slip     float64
	core     float64 // HU
	ribs     bool
	rib      float64 // 1 or -1 for a rib on one side only
	sacrum   bool
	gas      float64 // half axis in mm of the gas in the disc below
	calcium  float64
	fused    bool // bone in place of the disc below
	rim      float64
	narrow   float64 // mm the canal is less deep
	implants bool
	open     bool // no arch behind the canal

	at frame
}

// phantom is a drawn trunk in the axes of the patient, in mm.
type phantom struct {
	blocks []block
	lungs  bool
	aorta  bool
	noise  float64
	// zoom scales the drawn soft tissue values, as contrast agent does.
	soft float64
	// start turns the lowest vertebra, so that a curve stays in the trunk.
	start plane
	// cut takes mm off the upper end of the scan.
	cut float64
	// lungBase is where the lungs end: at the middle of T12.
	lungBase float64
}

const (
	drawnWidth, drawnDepth = 46.0, 34.0
	drawnDisc              = 90.0
	drawnCore              = 170.0
	drawnCanal             = 17.0
)

// lumbar is an unaltered column from T11 to the sacrum, with ribs and lungs.
func lumbar() *phantom {
	p := &phantom{lungs: true, noise: 12, soft: 50}
	for _, name := range []string{"T10", "T11", "T12", "L1", "L2", "L3", "L4", "L5", "S1"} {
		p.blocks = append(p.blocks, block{
			name: name, height: 28, disc: 9, core: drawnCore, ribs: name[0] == 'T', sacrum: name == "S1",
		})
	}
	return p
}

// find gives a drawn vertebra to change.
func (p *phantom) find(name string) *block {
	for i := range p.blocks {
		if p.blocks[i].name == name {
			return &p.blocks[i]
		}
	}
	panic("no vertebra " + name)
}

// build places the vertebrae from the feet to the head.
func (p *phantom) build() (low, high float64) {
	at := newFrame(Vec{0, 20, 0}, Vec{0, 0, 1}, Vec{0, -1, 0}).tilted(p.start)
	for i := len(p.blocks) - 1; i >= 0; i-- {
		b := &p.blocks[i]
		if i < len(p.blocks)-1 {
			below := p.blocks[i+1]
			// Half of the turn is before the disc and half behind it.
			half := plane{b: -math.Tan(b.lean / 2 * math.Pi / 180), c: math.Tan(b.bend / 2 * math.Pi / 180)}
			middle := below.at
			middle.origin = below.at.place(0, 0, below.height/2+b.disc/2)
			middle = middle.tilted(half)
			at = middle.tilted(half)
			at.origin = middle.place(0, b.slip, 0).plus(at.up.times(b.disc/2 + b.height/2))
		}
		b.at = at
	}
	p.lungBase = math.Inf(1)
	for _, b := range p.blocks {
		if b.name == "T12" {
			p.lungBase = b.at.origin[2]
		}
	}
	last := p.blocks[len(p.blocks)-1]
	return last.at.origin[2] - 45, p.blocks[0].at.origin[2] + 10 - p.cut
}

// local is frame.within without the counters of a coverage run, which many
// goroutines drawing at once would wait for.
func local(f *frame, p Vec) (u, v, h float64) {
	x, y, z := p[0]-f.origin[0], p[1]-f.origin[1], p[2]-f.origin[2]
	return x*f.left[0] + y*f.left[1] + z*f.left[2], x*f.front[0] + y*f.front[1] + z*f.front[2], x*f.up[0] + y*f.up[1] + z*f.up[2]
}

// top is the height of the upper endplate over the middle of the body.
func (b *block) top(u, v float64) float64 {
	r := math.Hypot(u/drawnWidth*2, v/drawnDepth*2)
	return b.height/2 - b.frontLoss*min(1, max(0, v/drawnDepth+0.5)) - b.middleLoss*max(0, 1-r*r)
}

// value is the density at a place without noise.
func (p *phantom) value(at Vec) float64 {
	trunk := math.Hypot(at[0]/98, (at[1]-10)/78)
	if trunk > 1 {
		return -1000
	}
	for i := range p.blocks {
		b := &p.blocks[i]
		if math.Abs(at[2]-b.at.origin[2]) > 60 {
			continue
		}
		if hu, ok := p.vertebra(i, at); ok {
			return hu
		}
	}
	for i := range p.blocks {
		if hu, ok := p.blocks[i].arch(at); ok {
			return hu
		}
	}
	x, y := at[0], at[1]
	switch {
	case p.aorta && math.Hypot(x-8, y+16) < 10:
		return 320
	case p.lungs && at[2] > p.lungBase && math.Abs(x) > 32 && trunk < 0.9:
		return -850
	case trunk > 0.85 || y < 0 && y > -6:
		return -100
	}
	return p.soft
}

// vertebra is the value in a body, its rim or the disc below.
func (p *phantom) vertebra(i int, at Vec) (float64, bool) {
	b := &p.blocks[i]
	u, v, h := local(&b.at, at)
	waist := 0.94 + 0.06*min(1, 4*h*h/(b.height*b.height))
	r := math.Hypot(u/drawnWidth*2, v/drawnDepth*2) / waist
	bottom, top := -b.height/2, b.top(u, v)
	if h >= bottom && h <= top && r <= 1 {
		edge := (1 - r) * drawnDepth / 2
		if min(edge, h-bottom, top-h) < 1.6 {
			return 550, true
		}
		return b.core, true
	}
	if b.rim > 0 && h >= bottom-2 && h <= bottom+5 && v > 0 && math.Abs(u) < 14 && math.Hypot(u, v) < math.Hypot(u, v)/r+b.rim {
		return 450, true
	}
	if b.sacrum && math.Abs(u) < 62 && v > -16 && v < 14 && h > -40 && h < 12 && (r > 1 || h < bottom && i == len(p.blocks)-1) {
		return 260, true
	}
	if i == len(p.blocks)-1 || r > 1/waist || h > bottom {
		return 0, false
	}
	below := &p.blocks[i+1]
	x, y, z := local(&below.at, at)
	if z < below.top(x, y) || z > below.height/2+b.disc+12 {
		return 0, false
	}
	flat := (h - bottom + b.disc/2) / (b.disc / 2 * 0.6)
	switch round := math.Hypot(u, v); {
	case b.fused:
		return 450, true
	case b.gas > 0 && math.Hypot(round/b.gas, flat) < 1:
		return -900, true
	case b.calcium > 0 && math.Hypot(round/b.calcium, flat) < 1:
		return 600, true
	}
	return drawnDisc, true
}

// arch is the value in the canal, the arch and the processes of a vertebra, and
// in its ribs.
func (b *block) arch(at Vec) (float64, bool) {
	u, v, h := local(&b.at, at)
	if b.implants && math.Abs(math.Abs(u)-14) < 4 && v > -45 && v < 5 && math.Abs(h) < 4 {
		return 3000, true
	}
	deep := drawnCanal - b.narrow
	back := v + drawnDepth/2 + deep/2 // from the middle of the canal
	if math.Abs(h) < b.height/2+b.disc && math.Abs(back) < deep/2 && math.Abs(u) < 11 {
		return 25, true
	}
	if !b.open && math.Abs(h) < b.height*0.36 && v < 0 {
		switch {
		case math.Hypot(u/16, back/(deep/2+5)) < 1 && back < deep/2+2:
			return 500, true
		case math.Abs(u) < 4 && back < 0 && back > -40:
			return 500, true
		case math.Abs(h) < 5 && math.Abs(u) < 38 && math.Abs(u) > 10 && math.Abs(back+3) < 4:
			return 400, true
		}
	}
	if (b.ribs || b.rib*u > 0) && math.Abs(u) >= 20 {
		t := (math.Abs(u) - 20) / 55
		if t <= 1 && math.Hypot(v+22+10*math.Sin(math.Pi*t), h-6+22*t) < 5 {
			return 450, true
		}
	}
	return 0, false
}

var usual = sync.OnceValues(func() (*Spine, error) {
	return Analyse(context.Background(), lumbar().scan(supine, millimetre), Options{})
})

// normal is the result for the unaltered phantom.
func normal(t *testing.T) *Spine {
	t.Helper()
	s, err := usual()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func vertebraOf(t *testing.T, s *Spine, label string) *Vertebra {
	t.Helper()
	for i := range s.Vertebrae {
		if s.Vertebrae[i].Label == label {
			return &s.Vertebrae[i]
		}
	}
	t.Fatalf("no vertebra %s among %d", label, len(s.Vertebrae))
	return nil
}

func discOf(t *testing.T, s *Spine, label string) (*Disc, *Alignment) {
	t.Helper()
	for i := range s.Discs {
		if s.Discs[i].Label == label {
			return &s.Discs[i], s.alignment(s.Discs[i].UpperLevel)
		}
	}
	t.Fatalf("no disc %s", label)
	return nil, nil
}

func near(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if !(math.Abs(got-want) <= tolerance) {
		t.Errorf("%s is %.2f, want %.2f ± %.2f", name, got, want, tolerance)
	}
}

// marks lists what is marked as "label measurement".
func marks(s *Spine) map[string]Review {
	out := map[string]Review{}
	for _, r := range s.LevelsToReview {
		out[r.Label+" "+r.Measurement] = r
	}
	return out
}

// onlyMarks fails when anything but the given marks is there, or one is missing.
func onlyMarks(t *testing.T, s *Spine, want ...string) {
	t.Helper()
	got := marks(s)
	for _, w := range want {
		if _, ok := got[w]; !ok {
			t.Errorf("%s is not marked", w)
		}
		delete(got, w)
	}
	for extra, r := range got {
		t.Errorf("%s is marked with %v against %v", extra, r.Value, r.Threshold)
	}
}

// refused checks that a series is refused for a reason.
func refused(t *testing.T, s Series, reason string) {
	t.Helper()
	_, err := Analyse(t.Context(), s, Options{})
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Reason != reason || refusal.Error() == "" {
		t.Errorf("got %v, want a refusal for %s", err, reason)
	}
}

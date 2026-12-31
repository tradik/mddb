package j2k

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// noisy fills a format with a wave and some noise, so that all passes have
// something to code.
func noisy(f Format, noise int) []uint16 {
	r := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- reproducible test data
	top := 1<<f.Precision - 1
	out := make([]uint16, 0, f.Width*f.Height)
	for i := range f.Width * f.Height {
		x, y := i%f.Width, i/f.Width
		v := (x*x+3*y*y)*top/4000 + r.IntN(top*noise/100+1)
		out = append(out, uint16(v&top)) // #nosec G115 -- small numbers of a test image
	}
	return out
}

func newPicture(width, height, precision int, signed bool) picture {
	f := Format{width, height, precision, signed}
	return picture{Format: f, samples: noisy(f, 5), levels: 3}
}

func checkDecode(t *testing.T, p picture) {
	t.Helper()
	got, err := Decode(p.encode(), p.Format)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, p.samples) {
		t.Fatal("the decoded samples differ")
	}
}

func TestRoundTrip(t *testing.T) {
	depths := []struct {
		bits   int
		signed bool
	}{{16, true}, {12, false}, {8, false}, {1, false}}
	for name, change := range map[string]func(p *picture){
		"plain":            func(*picture) {},
		"no wavelet":       func(p *picture) { p.levels = 0 },
		"more levels":      func(p *picture) { p.levels = 9 },
		"all levels":       func(p *picture) { p.levels = 32 },
		"small blocks":     func(p *picture) { p.blockX, p.blockY = 2, 3 },
		"wide blocks":      func(p *picture) { p.blockX, p.blockY = 10, 2 },
		"layers":           func(p *picture) { p.layers, p.blockX, p.blockY = 5, 4, 4 },
		"many layers":      func(p *picture) { p.layers = 70 },
		"precincts":        func(p *picture) { p.precincts, p.layers = []byte{0x33, 0x44, 0x54, 0x45}, 2 },
		"single precincts": func(p *picture) { p.precincts = []byte{0x00, 0x11, 0x21, 0x32} },
		"markers":          func(p *picture) { p.sop, p.eph, p.layers = true, true, 2 },
		"tiles":            func(p *picture) { p.tileWidth, p.tileHeight = 17, 13 },
		"tile-parts":       func(p *picture) { p.tileWidth, p.tileHeight, p.tileParts, p.layers = 40, 30, 3, 3 },
		"off the origin":   func(p *picture) { p.x0, p.y0, p.tileWidth, p.tileHeight = 5, 7, 23, 19 },
		"odd precincts":    func(p *picture) { p.x0, p.y0, p.precincts = 9, 3, []byte{0x22, 0x33, 0x43, 0x33} },
		"constant":         func(p *picture) { clear(p.samples) },
		"middle":           func(p *picture) { p.samples = slices.Repeat([]uint16{1 << (p.Precision - 1)}, len(p.samples)) },
		"extremes":         func(p *picture) { p.samples = noisy(p.Format, 100) },
		"one pixel":        func(p *picture) { *p = newPicture(1, 1, p.Precision, p.Signed) },
		"one odd pixel":    func(p *picture) { *p = newPicture(1, 1, p.Precision, p.Signed); p.x0, p.y0 = 1, 1 },
		"one row":          func(p *picture) { *p = newPicture(37, 1, p.Precision, p.Signed) },
		"one column":       func(p *picture) { *p = newPicture(1, 37, p.Precision, p.Signed); p.y0 = 3 },
		"comments and TLM": func(p *picture) {
			p.mainExtra, p.tileExtra = markerSegment(markerCOM, be16(1)), markerSegment(markerPLT, be16(1))
		},
		"component defaults": func(p *picture) { p.mainExtra = overruled(p) },
	} {
		for order := progressionLRCP; order <= progressionCPRL; order++ {
			// All depths and all orders, not every pair of them.
			depth := depths[order%len(depths)]
			t.Run(fmt.Sprintf("%s/order %d, %d bits", name, order, depth.bits), func(t *testing.T) {
				p := newPicture(53, 41, depth.bits, depth.signed)
				change(&p)
				p.progression = order
				checkDecode(t, p)
			})
		}
	}
}

// overruled returns a COC and a QCC with the right values, followed by a COD
// and a QCD with wrong ones, which must not win.
func overruled(p *picture) []byte {
	out := markerSegment(markerCOC, []byte{0, 0}, p.styleBytes())
	out = append(out, markerSegment(markerQCC, []byte{0}, p.qcd()[4:])...)
	wrong := *p
	wrong.levels, wrong.style = 1, styleReset
	return append(append(out, wrong.cod()...), wrong.qcd()...)
}

func TestTileParametersWin(t *testing.T) {
	p := newPicture(30, 30, 12, false)
	wrong := p
	wrong.levels, wrong.blockX, wrong.blockY = 1, 3, 3
	p.tileExtra = append(p.cod(), p.qcd()...)
	right := p.encode()
	// Replace the main header by the wrong one.
	head := len(p.siz()) + 2
	data := slices.Concat(right[:head], wrong.cod(), wrong.qcd(), right[head+len(p.cod())+len(p.qcd()):])
	got, err := Decode(data, p.Format)
	if err != nil || !slices.Equal(got, p.samples) {
		t.Fatalf("got %v, or other samples", err)
	}
}

func TestBlockStyles(t *testing.T) {
	for style := range styleUnknown {
		for _, layers := range []int{1, 4} {
			t.Run(fmt.Sprintf("%06b/%d layers", style, layers), func(t *testing.T) {
				p := newPicture(45, 39, 16, true)
				p.style, p.layers = style, layers
				p.samples = noisy(p.Format, 20)
				checkDecode(t, p)
			})
		}
	}
}

package aorta

import (
	"context"
	"math"
	"sync"
	"testing"

	"mddb/internal/segment"
)

// phantom is a drawn trunk in the axes of the patient, in mm, with z from 0 at
// the feet.
type phantom struct {
	height float64
	// lumen is the value of the blood, vein that of the vena cava.
	lumen, vein float64
	noise       float64
	radius      float64 // of the outer wall
	// split is the height of the bifurcation, 0 for none.
	split float64
	// lungs is the height from which on there are lungs, 0 for none.
	lungs float64
	// sway moves the vessel from side to side.
	sway float64
	// bulge is mm added to the radius around bulgeAt, over about bulgeMm.
	bulge, bulgeAt, bulgeMm float64
	// layer is the thickness in mm of tissue without contrast agent inside the
	// wall on the left, between layerLow and layerHigh.
	layer, layerLow, layerHigh, layerHu float64
	// flap is a line across the vessel there, and second the value beyond it.
	flap   bool
	second float64
	// calcium is the part of the circumference with calcium in the wall there.
	calcium float64
	gas     bool
	// muscle wraps the vessel in so many mm of soft tissue there.
	muscle float64
	metal  bool
	absent bool
	// extras are the kidneys and the bowel with contrast agent.
	extras bool
}

const (
	drawnWall  = 1.5
	drawnSoft  = 50.0
	drawnBody  = 20.0 // y of the middle of the vertebral bodies
	drawnX     = 8.0
	drawnY     = -13.0
	drawnIliac = 7.0
)

// native is an unaltered abdomen without contrast agent, enhanced one with it.
func native() *phantom {
	return &phantom{height: 165, lumen: 42, vein: 42, noise: 8, radius: 11, split: 50, lungs: 145}
}

func enhanced() *phantom {
	p := native()
	p.lumen, p.vein, p.extras = 320, 130, true
	return p
}

func (p *phantom) scan(directions [3]vec, spacing segment.Spacing) Series {
	return drawn(p.value, p.noise, vec{-90, -82, 0}, vec{90, 76, p.height}, directions, spacing)
}

func (p *phantom) usual() Series { return p.scan(supine, usualSpacing) }

// middle is the centreline and how it leans.
func (p *phantom) middle(z float64) (x, y, leanX float64) {
	turn := 2 * math.Pi * z / 130
	return drawnX + p.sway*math.Sin(turn), drawnY, p.sway * 2 * math.Pi / 130 * math.Cos(turn)
}

// tortuosity is the length of the drawn line between two heights by their
// distance.
func (p *phantom) tortuosity(low, high float64) float64 {
	length := 0.0
	ax, _, _ := p.middle(low)
	first, last := ax, ax
	for z := low; z < high; z++ {
		x, _, _ := p.middle(min(high, z+1))
		length += math.Hypot(x-last, min(high, z+1)-z)
		last = x
	}
	return length / math.Hypot(last-first, high-low)
}

func (p *phantom) outer(z float64) float64 {
	d := (z - p.bulgeAt) / max(1, p.bulgeMm)
	return p.radius + p.bulge*math.Exp(-d*d)
}

// value is the density at a place without noise.
func (p *phantom) value(at vec) float64 {
	x, y, z := at[0], at[1], at[2]
	trunk := math.Hypot(x/86, y/72)
	if trunk > 1 {
		return -1000
	}
	if hu, ok := p.bone(x, y, z); ok {
		return hu
	}
	if !p.absent {
		if hu, ok := p.vessels(x, y, z); ok {
			return hu
		}
	}
	return p.around(x, y, z, trunk)
}

func (p *phantom) bone(x, y, z float64) (float64, bool) {
	r := math.Hypot(x/23, (y-drawnBody)/17)
	switch disc := math.Mod(z, 36) < 9; {
	case r <= 1 && disc:
		return 90, true
	case r > 0.92 && r <= 1:
		return 550, true
	case r <= 1:
		return 180, true
	case math.Hypot(x/10, (y-45)/8) < 1:
		return 25, true
	case math.Hypot(x/16, (y-46)/13) < 1 && !disc:
		return 500, true
	case math.Abs(x) < 4 && y > 50 && y < 68 && !disc:
		return 450, true
	}
	return 0, false
}

// vessels is the value in the aorta, its branches and the vena cava.
func (p *phantom) vessels(x, y, z float64) (float64, bool) {
	cx, cy, lean := p.middle(z)
	if z < p.split {
		below := p.split - z
		for _, side := range [2]float64{-1, 1} {
			r := math.Hypot((x-cx-side*(5.5+0.45*below))*0.91, y-cy)
			if r < drawnIliac {
				return p.tube(r, drawnIliac), true
			}
		}
	} else if hu, ok := p.aorta((x-cx)/math.Hypot(1, lean), y-cy, z); ok {
		return hu, true
	}
	if math.Hypot((x+25)/11, (y+8)/8) < 1 {
		return p.vein, true
	}
	return 0, false
}

func (p *phantom) tube(r, outer float64) float64 {
	if r > outer-drawnWall {
		return drawnSoft
	}
	return p.lumen
}

// aorta is the value at a place relative to the middle of the vessel.
func (p *phantom) aorta(u, v, z float64) (float64, bool) {
	outer, r := p.outer(z), math.Hypot(u, v)
	altered := z >= p.layerLow && z <= p.layerHigh
	angle := math.Abs(math.Atan2(v, u)) / math.Pi // 0 on the left, 1 on the right
	switch {
	case altered && p.metal && math.Abs(r-outer+1) < 1:
		return 12000, true // the struts of a stent
	case altered && p.gas && math.Hypot(u-outer+4, v) < 2.5:
		return -900, true
	case altered && p.calcium > 0 && angle <= p.calcium && math.Abs(r-outer+1) < 1:
		return 900, true
	case r > outer && altered && r < outer+p.muscle && v > -outer*0.8:
		return drawnSoft, true
	case r > outer:
		return 0, false
	case altered && p.flap && math.Abs(u-2) < 0.9 && r < outer-drawnWall:
		return drawnSoft, true
	case altered && p.flap && u > 2 && r < outer-drawnWall:
		return p.second, true
	case altered && p.layer > 0 && math.Hypot(u+p.layer/2, v) > outer-drawnWall-p.layer/2:
		return p.layerHu, true
	}
	return p.tube(r, outer), true
}

// around is the value outside bone and vessels.
func (p *phantom) around(x, y, z, trunk float64) float64 {
	if trunk > 0.9 {
		return -100
	}
	if trunk > 0.8 {
		return drawnSoft
	}
	if p.lungs > 0 && z > p.lungs {
		if math.Hypot(x-drawnX, y-drawnY) > 15 && math.Hypot(x, y-drawnBody) > 28 && y < 50 {
			return -850
		}
		return -100
	}
	for _, side := range [2]float64{-1, 1} {
		if math.Hypot((x-side*43)/16, (y-24)/17) < 1 {
			return drawnSoft
		}
		if p.extras && math.Hypot(math.Hypot((x-side*52)/14, (y+14)/16), (z-130)/40) < 1 {
			return 210
		}
	}
	if p.extras && math.Hypot(x-24, y+42) < 12 && math.Abs(z-100) < 25 {
		return 420 // bowel
	}
	if y > 38 {
		return drawnSoft
	}
	return -100
}

// Results several tests look at.
var (
	nativeResult = sync.OnceValues(func() (*Aorta, error) {
		return Analyse(context.Background(), native().usual(), Options{})
	})
	enhancedResult = sync.OnceValues(func() (*Aorta, error) {
		return Analyse(context.Background(), enhanced().usual(), Options{})
	})
)

func must(t *testing.T, result func() (*Aorta, error)) *Aorta {
	t.Helper()
	a, err := result()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

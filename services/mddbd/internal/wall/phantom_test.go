package wall

import (
	"math"

	"mddb/internal/segment"
)

// Ways to lie in the scanner, as directions of columns, rows and slices.
var (
	supine    = [3]Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	prone     = [3]Vec{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	onTheSide = [3]Vec{{0, 1, 0}, {-1, 0, 0}, {0, 0, -1}}
	usual     = segment.Spacing{Slice: 2, Row: 1.5, Column: 1.5}
)

const (
	drawnFat, drawnMuscle = -100.0, 55.0
	halfWidth, halfDepth  = 160.0, 115.0
	muscleThick           = 12.0
	alba                  = 3.0
)

// hole is a drawn opening in the muscles with a sac beyond it.
type hole struct {
	angle, z      float64 // degrees to the left of the front, and mm
	width, length float64
	// sacWidth, sacLength and height are the size of the sac, half an ellipsoid
	// that stands on the muscles.
	sacWidth, sacLength, height float64
	// chord is the width of the sac in a straight line, 0 when it hardly differs.
	chord    float64
	bowel    bool
	solid    bool // soft tissue in the sac
	noBorder bool
	toSkin   bool    // gas runs out through the skin
	bag      bool    // a film lies over it
	neckMm   float64 // fat between the opening and what is in the sac
}

func (h *hole) ml() float64 {
	return 2.0 / 3 * math.Pi * h.sacWidth / 2 * h.sacLength / 2 * h.height / 1000
}

// phantom is a drawn trunk in the axes of the patient, in mm.
type phantom struct {
	low, high float64
	// fat is the thickness of the subcutaneous fat.
	fat   float64
	noise float64
	// between is the distance of the rectus muscles.
	between float64
	holes   []hole
	// navel is the height of an umbilicus, 0 for none.
	navel float64
	// navelFat is the fat over it when that is more than 5 mm.
	navelFat float64
	// aside is how far the midline lies to the left of the middle of the body.
	aside float64
	// vessel draws a vessel through the muscles.
	vessel bool
	scar   bool
	// fascia draws a thin sheet inside the subcutaneous fat.
	fascia bool
	// fullBowel widens one loop of bowel, so that it holds much gas.
	fullBowel bool
	// pelvis draws femoral heads and pubic bones, whose top is at 40 mm.
	pelvis bool
	// cords are the diameters of the cords on the right and the left.
	cords    [2]float64
	cordGas  bool
	arm      bool
	lungFrom float64 // height of the diaphragm, 0 for no lungs
	stomach  float64 // diameter of gas behind the heart, over 40 mm
	chestFat bool    // fat behind the heart
	softLump bool    // soft tissue on the layer
	// parted are heights with another distance of the rectus muscles.
	parted []parted
	// sternum is the height of the tip of the xiphoid process, 0 for none, and
	// sternumTop where the bone begins, 0 for the top of the scan.
	sternum, sternumTop float64
	broadTip            bool
	// ribs draws ribs under the edges of the rectus muscles above this height.
	ribs float64
	// secondNavel is the height of another hollow.
	secondNavel float64
}

// parted is a part of the midline with its own distance of the rectus muscles.
type parted struct{ from, to, mm float64 }

// apart is the distance of the rectus muscles at a height.
func (p *phantom) apart(z float64) float64 {
	for _, part := range p.parted {
		if z >= part.from && z < part.to {
			return part.mm
		}
	}
	return p.between
}

// front is the bone in the front of the chest.
func (p *phantom) front(x, y, z, depth float64) bool {
	if y > 0 || depth > -3 || depth < -11 {
		return false
	}
	if p.ribs > 0 && z > p.ribs && math.Abs(x) > p.apart(z)/2+3 && math.Abs(x) < p.apart(z)/2+20 {
		return true
	}
	half := 17.0
	if !p.broadTip && z < p.sternum+20 {
		half = 6
	}
	return p.sternum > 0 && z > p.sternum && (p.sternumTop == 0 || z < p.sternumTop) && math.Abs(x) < half
}

func plain() *phantom { return &phantom{low: 110, high: 200, fat: 25, noise: 10, between: 16} }

// polar is the radius of an ellipse in a direction.
func polar(a, b, sin, cos float64) float64 { return a * b / math.Hypot(b*sin, a*cos) }

// value is the density at a place without noise.
func (p *phantom) value(at Vec) float64 {
	x, y, z := at[0], at[1], at[2]
	if x*x+y*y > 172*172 && !p.arm { // well outside the body
		return -1000
	}
	r := math.Hypot(x, y)
	sin, cos := 0.0, 1.0
	if r > 0 {
		sin, cos = x/r, -y/r
	}
	skin := polar(halfWidth, halfDepth, sin, cos)
	outer := polar(halfWidth-p.fat, halfDepth-p.fat, sin, cos)
	if p.arm && math.Hypot(x+230, y) < 35 {
		return drawnMuscle
	}
	for _, navel := range []float64{p.navel, p.secondNavel} { // the skin comes down to the layer
		if off := math.Hypot(x-p.aside, z-navel); navel > 0 && y < 0 && off < 14 {
			skin -= (p.fat - max(5, p.navelFat)) * min(1, (14-off)/7)
		}
	}
	angle := math.Atan2(sin, cos)
	depth := r - outer
	for i := range p.holes {
		h := &p.holes[i]
		if hu, ok := h.value(angle, z, depth, outer, skin-r); ok {
			return hu
		}
	}
	if p.pelvis && z < -40 { // the legs
		if off := math.Hypot(math.Abs(x)-75, y); off > 62 {
			return -1000
		} else if off < 40 {
			return drawnMuscle
		}
		return drawnFat
	}
	switch {
	case r > skin:
		return -1000
	case r > skin-2.5:
		return 40
	}
	if hu, ok := p.bone(x, y, z); ok {
		return hu
	}
	if depth > 0 {
		return p.beyond(x, y, z, depth)
	}
	if p.front(x, y, z, depth) {
		return 260
	}
	if hu, ok := p.chest(x, y, z, depth); ok {
		return hu
	}
	thick := muscleThick
	switch {
	case y < 0 && math.Abs(x-p.aside) < p.apart(z)/2:
		thick = alba
	case y > 40:
		thick = 35
	}
	if p.vessel && math.Abs(x-60) < 1.5 && math.Abs(z-160) < 1.5 {
		return drawnMuscle
	}
	if depth > -thick {
		return drawnMuscle
	}
	return p.inside(x, y)
}

func (p *phantom) inside(x, y float64) float64 {
	if p.fullBowel && math.Hypot(x, y-10) < 19 {
		return -980
	}
	for _, loop := range [][2]float64{{-60, -20}, {-20, -30}, {25, -25}, {65, -10}, {0, 15}} {
		switch off := math.Hypot(x-loop[0], y-loop[1]); {
		case off < 9:
			return -980
		case off < 15:
			return 35
		}
	}
	return drawnFat
}

// beyond is the value in the subcutaneous fat.
func (p *phantom) beyond(x, y, z, depth float64) float64 {
	switch {
	case p.vessel && math.Hypot(x-60, z-160) < 2 && y < 0:
		return 60
	case p.fascia && y < 0 && math.Abs(x) < 80 && depth > 11 && depth < 13.5:
		return 30
	case p.scar && y < 0 && x > 13 && x < 17:
		return 30
	case p.softLump && y < 0 && math.Hypot(math.Hypot(x-60, z-160)/18, depth/14) < 1:
		return drawnMuscle
	}
	for side, cord := range p.cords {
		middle := float64(side*2-1) * 32
		if off := math.Hypot(x-middle, depth-4-cord/2); cord > 0 && y < 0 && z < 60 && off < cord/2 {
			if p.cordGas && cord > 20 && off < cord/4 {
				return -900
			}
			return 40
		}
	}
	return drawnFat
}

func (p *phantom) bone(x, y, z float64) (float64, bool) {
	if math.Hypot(x, y-55) < 20 {
		return 230, true
	}
	if !p.pelvis {
		return 0, false
	}
	for _, side := range []float64{-85, 85} {
		if math.Hypot(math.Hypot(x-side, y-10), z-20) < 24 {
			return 300, true
		}
		if math.Hypot(math.Hypot(x-side, y+15), z-85) < 9 { // the front end of the iliac wing
			return 300, true
		}
	}
	return 350, math.Abs(x) < 40 && y > -75 && y < -55 && z > 5 && z < 40
}

func (p *phantom) chest(x, y, z, depth float64) (float64, bool) {
	if p.lungFrom == 0 || z < p.lungFrom || depth > -muscleThick || y > 60 {
		return 0, false
	}
	if math.Abs(x) > 30 && y > -30 {
		return -850, true
	}
	switch {
	case math.Hypot(x, y-8) < p.stomach/2 && z < p.lungFrom+45:
		return -950, true
	case p.chestFat && math.Abs(x) < 28 && y > -20 && y < 30 && z < p.lungFrom+45:
		return drawnFat, true
	}
	return 45, true
}

// value is the density in the opening and the sac. depth is counted from the
// outer side of the muscles, and under from the skin.
func (h *hole) value(angle, z, depth, outer, under float64) (float64, bool) {
	u, v := (angle-h.angle*math.Pi/180)*outer, z-h.z
	neck := math.Hypot(u/(h.width/2), v/(h.length/2))
	if h.bag && neck < 1 && under > -3 && under < -1 {
		return 40, true
	}
	if h.toSkin && neck < 1 && depth > -40 && under > -2 {
		if neck < 0.7 {
			return -980, true
		}
		return 40, true
	}
	if depth <= 0 {
		if neck >= 1 || depth < -30 {
			return 0, false
		}
		if !h.bowel {
			return drawnFat, depth > -muscleThick
		}
		if neck < 0.65 {
			return -900, true
		}
		return 40, true
	}
	out := math.Hypot(math.Hypot(u/(h.sacWidth/2), v/(h.sacLength/2)), depth/h.height)
	const border = 1.12
	switch {
	case h.noBorder, out > border:
		return 0, false
	case out > 1:
		return 45, true
	case h.bowel && out < 0.75:
		return -900, true
	case h.bowel, h.solid && depth > h.neckMm:
		return 40, true
	}
	return drawnFat, true
}

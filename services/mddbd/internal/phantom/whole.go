package phantom

import "math"

// More organs and bones, named as in package locate. Only Whole draws them.
const (
	Stomach          = "stomach"
	Pancreas         = "pancreas"
	UrinaryBladder   = "urinaryBladder"
	LeftPsoas        = "leftPsoas"
	RightPsoas       = "rightPsoas"
	LeftFemoralHead  = "leftFemoralHead"
	RightFemoralHead = "rightFemoralHead"
)

// More are the shapes of those that are ellipsoids.
var More = map[string]Ellipsoid{
	Stomach:          {[3]float64{55, -112, 20}, [3]float64{35, 22, 42}},
	Pancreas:         {[3]float64{50, -70, -28}, [3]float64{38, 11, 14}},
	UrinaryBladder:   {[3]float64{0, -65, -270}, [3]float64{35, 28, 30}},
	LeftFemoralHead:  {[3]float64{HeadSide, headBack, headUp}, [3]float64{HeadRadius, HeadRadius, HeadRadius}},
	RightFemoralHead: {[3]float64{-HeadSide, headBack, headUp}, [3]float64{HeadRadius, HeadRadius, HeadRadius}},
}

const (
	// HeadSide is how far from the middle the heads of the thigh bones lie,
	// HeadRadius their radius in mm.
	HeadSide, HeadRadius = 90, 24
	headBack, headUp     = -30, -290
	// LumbarEnd is the height of the lower end of the lowest lumbar vertebra, whose
	// middle is that of the spine. A disc parts it from the sacrum.
	LumbarEnd = -195
	discMm    = 8
	// StomachGas is where the gas in the stomach begins, on the front of it.
	StomachGas = -122
	// pelvisUp is where the part of the body begins that Whole draws itself.
	pelvisUp = -100
)

// Whole is a scan without contrast agent from the lungs to the thighs. It has the
// organs of Plain, those of More, both psoas muscles, ribs and the bones of the
// pelvis.
func Whole() *Body {
	b := Plain()
	b.Low = -400
	for name, hu := range map[string]float64{
		Stomach: 25, Pancreas: 38, UrinaryBladder: 5, LeftPsoas: 55, RightPsoas: 55, LeftFemoralHead: 320, RightFemoralHead: 320,
	} {
		b.Density[name] = hu
	}
	b.Missing = map[string]bool{}
	b.Extra = b.whole
	return b
}

// whole is the value where Whole draws something else than Plain.
func (b *Body) whole(x, y, z float64) (hu float64, ok bool) {
	if hu, ok = b.moreOrgan(x, y, z); ok {
		return hu, true
	}
	wall := math.Hypot(x/150, (y+45)/100)
	if z > pelvisUp {
		// The ribs slope down towards the front.
		rib := wall > 0.97 && wall < 1.03 && math.Abs(x) > 45 && math.Mod(z-0.7*y-pelvisUp+200, 30) < 11
		return 500, rib && z > -80
	}
	for _, kidney := range []string{LeftKidney, RightKidney} {
		if Organs[kidney].Holds(x, y, z) {
			return 0, false
		}
	}
	name := LeftPsoas
	if x < 0 {
		name = RightPsoas
	}
	switch {
	case z >= LumbarEnd && math.Hypot(x, y) < 20:
		return 320, true
	case z > LumbarEnd-discMm && math.Hypot(x, y) < 20:
		return 80, true
	case pelvicBone(math.Abs(x), y, z):
		return 450, true
	case z > -255 && math.Hypot((math.Abs(x)-42)/16, (y+22)/17) < 1 && !b.Missing[name]:
		return b.Density[name], true
	case wall > 1 && wall <= 1.08:
		return 55, true // muscle
	}
	return -100, true
}

// moreOrgan is the value where one of the organs of More lies, without the psoas
// muscles.
func (b *Body) moreOrgan(x, y, z float64) (hu float64, ok bool) {
	for _, name := range []string{Stomach, Pancreas, UrinaryBladder, LeftFemoralHead, RightFemoralHead} {
		if b.Missing[name] || !More[name].Holds(x, y, z) {
			continue
		}
		if name == Stomach && y < StomachGas {
			return -950, true
		}
		return b.Density[name], true
	}
	return 0, false
}

// pelvicBone reports whether a place, x from the middle, lies in the sacrum, a hip
// bone or a thigh bone below its head.
func pelvicBone(x, y, z float64) bool {
	if up := (z + 310) / (310 + LumbarEnd - discMm); up > 0 && up < 1 && x < 12+33*up && math.Abs(y) < 14 {
		return true // sacrum
	}
	// The wing of the ilium, and its end at the joint with the sacrum.
	if z < -170 && z > -262 && x > 80 && x < 140 && math.Abs(y+20+x/4) < 9 {
		return true
	}
	if z < -205 && z > -245 && x > 49 && x <= 80 && math.Abs(y+(x-49)*1.3) < 9 {
		return true
	}
	dx, dy, dz := x-HeadSide, y-headBack, z-headUp
	from := math.Hypot(math.Hypot(dx, dy), dz)
	if from > HeadRadius+4 && from < HeadRadius+13 && dx < 0.45*from && dz > -0.5*from {
		return true // the socket
	}
	// The neck and the shaft of the thigh bone.
	along := math.Min(math.Max((dx*40-dz*30)/2500, 0), 1)
	neck := math.Hypot(math.Hypot(dx-40*along, dy), dz+30*along)
	return neck < 13 || math.Hypot(dx-40, dy) < 14 && dz < -25
}

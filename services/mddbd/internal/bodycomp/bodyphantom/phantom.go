// Package bodyphantom draws the trunk of an adult as a CT series, with fat and
// muscle of known areas and a dense focus of known size and place. Only tests use
// it.
package bodyphantom

import (
	"math"

	"mddb/internal/spine"
)

// Vec is a place in the axes of the patient, in mm.
type Vec = spine.Vec

// The tissues.
const (
	Air = iota
	Skin
	SubcutaneousFat
	VisceralFat
	Muscle
	Bone
	Organ
	Stone
	Lung
	Table
	Arm
	Gas
	Collecting
)

// density are the values of the tissues in HU; Stone and Organ are set in Body.
var density = map[int]float64{
	Air: -1000, Skin: 40, SubcutaneousFat: -105, VisceralFat: -100, Muscle: 50, Bone: 600, Lung: -850, Table: 200, Arm: 50, Gas: -1000, Collecting: 10,
}

// Ball is an ellipsoid along the axes of the patient.
type Ball struct{ Centre, Radius Vec }

func (b Ball) holds(p Vec) bool {
	sum := 0.0
	for i := range p {
		d := (p[i] - b.Centre[i]) / b.Radius[i]
		sum += d * d
	}
	return sum <= 1
}

// Tube is a round tube between two places.
type Tube struct {
	From, To Vec
	Radius   float64
}

func (t Tube) holds(p Vec) bool {
	var way, off Vec
	long, at := 0.0, 0.0
	for i := range p {
		way[i], off[i] = t.To[i]-t.From[i], p[i]-t.From[i]
		long, at = long+way[i]*way[i], at+way[i]*off[i]
	}
	at = max(0, min(1, at/long))
	sum := 0.0
	for i := range p {
		d := off[i] - at*way[i]
		sum += d * d
	}
	return sum <= t.Radius*t.Radius
}

// Body is a drawn trunk around the axis x = 0, y = 0. The spine lies at the
// back, the scan runs from Low to High.
type Body struct {
	// HalfWide and HalfDeep are the half axes of the outline.
	HalfWide, HalfDeep   float64
	SkinMm, FatMm, Wall  float64
	Low, High            float64
	Arms, Table, NoSpine bool
	// Gap is the width of the gap in the wall in the middle of the belly.
	Gap float64
	// Lungs start at LungZ, the iliac wings end at CrestZ, legs at LegZ.
	LungZ, CrestZ, LegZ float64
	// Kidneys are drawn with KidneyHu.
	Kidneys  []Ball
	KidneyHu float64
	Stones   []Ball
	StoneHu  float64
	Ribs     []Ball
	Bubbles  []Ball
	System   []Tube
	Noise    float64
	// MuscleHu is 0 for the usual value.
	MuscleHu float64
}

// The places of the drawn spine.
const (
	SpineY, SpineHalfWide, SpineHalfDeep = 45, 23, 17
	psoasX, psoasRadius                  = 40, 14
	backHalf                             = 50
)

// New is an adult without a stone.
func New() *Body {
	return &Body{
		HalfWide: 160, HalfDeep: 110, SkinMm: 2, FatMm: 20, Wall: 14, Low: -60, High: 60,
		LungZ: math.Inf(1), CrestZ: math.Inf(-1), LegZ: math.Inf(-1), KidneyHu: 32, StoneHu: 900,
		Kidneys: []Ball{{Vec{80, 25, 0}, Vec{26, 26, 50}}, {Vec{-80, 25, 0}, Vec{26, 26, 50}}},
	}
}

func holdsAny(balls []Ball, p Vec) bool {
	for _, b := range balls {
		if b.holds(p) {
			return true
		}
	}
	return false
}

// Tissue is what lies at a place.
func (b *Body) Tissue(p Vec) int {
	x, y, z := p[0], p[1], p[2]
	if z < b.LegZ {
		if math.Hypot(math.Abs(x)-85, y) < 70 {
			return Muscle
		}
		return b.beside(p)
	}
	oval := func(in float64) bool { return math.Hypot(x/(b.HalfWide-in), y/(b.HalfDeep-in)) <= 1 }
	switch {
	case !oval(0):
		return b.beside(p)
	case !oval(b.SkinMm):
		return Skin
	case holdsAny(b.Ribs, p):
		return Bone
	case !oval(b.SkinMm + b.FatMm):
		return SubcutaneousFat
	}
	if !oval(b.SkinMm + b.FatMm + b.Wall) {
		if y < 0 && math.Abs(x) < b.Gap/2 {
			return SubcutaneousFat
		}
		return Muscle
	}
	return b.within(p)
}

func (b *Body) beside(p Vec) int {
	x, y := math.Abs(p[0]), p[1]
	switch {
	case b.Arms && math.Hypot(x-b.HalfWide-38, y) < 35:
		return Arm
	case b.Table && math.Abs(y-b.HalfDeep-4) < 1 && x < 190, b.Table && math.Abs(y-b.HalfDeep-40) < 1 && x < 150:
		return Table
	}
	return Air
}

func (b *Body) within(p Vec) int {
	x, y, z := p[0], p[1], p[2]
	if holdsAny(b.Stones, p) {
		return Stone
	}
	for _, t := range b.System {
		if t.holds(p) {
			return Collecting
		}
	}
	switch {
	case !b.NoSpine && math.Hypot(x/SpineHalfWide, (y-SpineY)/SpineHalfDeep) <= 1:
		return Bone
	case z < b.CrestZ && math.Abs(math.Abs(x)-95) < 25 && math.Abs(y-20) < 6:
		return Bone
	case holdsAny(b.Bubbles, p):
		return Gas
	case holdsAny(b.Kidneys, p):
		return Organ
	case z > b.LungZ && y < 40:
		return Lung
	case y > SpineY+SpineHalfDeep && math.Abs(x) < backHalf, math.Hypot(math.Abs(x)-psoasX, y-SpineY) < psoasRadius:
		return Muscle
	}
	return VisceralFat
}

func (b *Body) value(p Vec) float64 {
	switch t := b.Tissue(p); {
	case t == Stone:
		return b.StoneHu
	case t == Organ:
		return b.KidneyHu
	case t == Muscle && b.MuscleHu != 0:
		return b.MuscleHu
	default:
		return density[t]
	}
}

// AreaCm2 is the true area of tissues at a height.
func (b *Body) AreaCm2(z float64, tissues ...int) float64 {
	const step = 0.5
	n := 0
	for x := -200.0; x < 200; x += step {
		for y := -150.0; y < 150; y += step {
			t := b.Tissue(Vec{x, y, z})
			for _, want := range tissues {
				if t == want {
					n++
				}
			}
		}
	}
	return float64(n) * step * step / 100
}

// Levels are vertebrae of the drawn spine, 38 mm from one to the next, the third
// lumbar one in the middle at z.
func Levels(z float64, names ...string) *spine.Spine {
	s := &spine.Spine{LabelsCertain: true}
	for i, name := range names {
		at := spine.Place{Mm: Vec{0, SpineY, z + 38*float64(len(names)/2-i)}}
		s.Centreline = append(s.Centreline, at)
		s.Vertebrae = append(s.Vertebrae, spine.Vertebra{
			Level: i + 1, Label: name, Centre: at, WidthMm: 2 * SpineHalfWide, DepthMm: 2 * SpineHalfDeep,
			Heights: spine.Heights{AnteriorMm: 28, MiddleMm: 28, PosteriorMm: 28},
		})
		s.Discs = append(s.Discs, spine.Disc{UpperLevel: i + 1, LowerLevel: i + 2, Label: name + "/", Centre: at,
			Heights: spine.Heights{AnteriorMm: 10, MiddleMm: 10, PosteriorMm: 10}})
	}
	return s
}

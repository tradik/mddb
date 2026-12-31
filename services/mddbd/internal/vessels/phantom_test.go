package vessels

import (
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// pipe is a drawn vessel between two places with the radius of its lumen at both.
type pipe struct {
	name   string
	a, b   Vec
	ra, rb float64
	hu     float64
	// middle is the bulge (above 0) or pinch (below 0) of the radius in mm at the
	// part of the length at, over about wide mm.
	middle, at, wide float64
	// stopFrom and stopTo is the part of the length without contrast agent.
	stopFrom, stopTo float64
	// calcium is the part of the circumference with calcium in the wall from the
	// origin on, over 14 mm.
	calcium float64
	// clot is the half length in mm of a part without contrast agent in the middle.
	clot float64
}

const (
	drawnWall = 0.8
	softHu    = 50.0
	fatHu     = -100.0
	aortaX    = 8.0
	aortaY    = -13.0
)

// phantom is a drawn trunk in the axes of the patient, in mm, z from the feet.
type phantom struct {
	low, high     float64
	artery, vein  float64 // of the blood
	portal        float64
	kidney, liver float64
	spleen        float64
	pelvis        float64 // of the collecting system, 0 for none
	noise         float64
	split         float64 // height of the bifurcation
	pipes         []pipe
	bowel         float64
	// heads are the femoral heads.
	heads bool
	// bulge is by how many mm the left iliac artery is wider 22 mm below the
	// bifurcation.
	bulge float64
	// extra draws over everything.
	extra func(p Vec) (float64, bool)
}

func (p *phantom) add(name string, hu, first, last float64, places ...Vec) {
	n := float64(len(places) - 1)
	for i := range len(places) - 1 {
		part := func(k int) float64 { return first + (last-first)*float64(k)/n }
		p.pipes = append(p.pipes, pipe{name: name, a: places[i], b: places[i+1], ra: part(i), rb: part(i + 1), hu: hu})
	}
}

// change alters the longest piece of a vessel.
func (p *phantom) change(name string, how func(*pipe)) {
	best := -1
	for i := range p.pipes {
		if v := &p.pipes[i]; v.name == name && (best < 0 || distance(v.a, v.b) > distance(p.pipes[best].a, p.pipes[best].b)) {
			best = i
		}
	}
	how(&p.pipes[best])
}

func (p *phantom) arteries() {
	a := p.artery
	p.add("coeliac", a, 3.6, 3.6, Vec{8, -20, 150}, Vec{8, -40, 148})
	p.add("splenic", a, 3, 2.8, Vec{8, -40, 148}, Vec{40, -32, 156}, Vec{78, -8, 158})
	p.add("hepatic", a, 3, 2.6, Vec{8, -40, 148}, Vec{-20, -46, 146}, Vec{-48, -52, 156})
	p.add("sma", a, 3.6, 2.6, Vec{8, -20, 135}, Vec{8, -42, 124}, Vec{8, -43, 70})
	p.add("sma", a, 2.6, 0.5, Vec{8, -43, 70}, Vec{4, -42, 35})
	p.add("renalLeft", a, 3.5, 3.3, Vec{17, -13, 115}, Vec{58, -13, 108})
	p.add("renalRight", a, 3.5, 3.4, Vec{0, -12, 110}, Vec{-19, 0, 109})
	p.add("renalRight", a, 3.4, 3.2, Vec{-19, 0, 109}, Vec{-58, -9, 107})
	p.add("ima", a, 1.6, 1.4, Vec{14, -20, 78}, Vec{24, -30, 62}, Vec{32, -30, 20})
}

func (p *phantom) veins() {
	v := p.vein
	p.add("renalVeinLeft", v, 3, 3, Vec{-12, -18, 118}, Vec{8, -31, 118}, Vec{30, -24, 118}, Vec{58, -21, 122})
	p.add("renalVeinRight", v, 3, 3, Vec{-26, -17, 116}, Vec{-58, -18, 119})
	p.add("hepaticVein", v, 3.5, 3, Vec{-24, -20, 153}, Vec{-62, -26, 156})
	p.add("iliacVeinRight", v, 4.5, 4.5, Vec{-26, -12, 38}, Vec{-46, -4, p.low - 5})
	p.add("iliacVeinLeft", v, 4, 4, Vec{-26, -10, 38}, Vec{-6, -1, 26}, Vec{42, 3, p.low - 5})
	p.add("portal", p.portal, 6, 6, Vec{-48, -44, 140}, Vec{-12, -40, 125})
	p.add("splenicVein", p.portal, 4, 3.6, Vec{-12, -40, 125}, Vec{8, -56, 126}, Vec{40, -46, 138}, Vec{78, -10, 146})
	p.add("smv", p.portal, 4.5, 4, Vec{-12, -40, 125}, Vec{-8, -46, 80})
	p.add("smv", p.portal, 4, 0.5, Vec{-8, -46, 80}, Vec{-6, -48, 30})
}

// arterial, venous and native are unaltered trunks at three times after the
// contrast agent.
func arterial() *phantom {
	p := &phantom{
		high: 172, artery: 330, vein: 85, portal: 70, kidney: 190, liver: 65, spleen: 120, noise: 9, split: 50, bowel: 420,
	}
	p.arteries()
	p.veins()
	return p
}

func venous() *phantom {
	p := &phantom{
		high: 172, artery: 165, vein: 175, portal: 190, kidney: 195, liver: 105, spleen: 120, noise: 9, split: 50, bowel: 420,
	}
	p.arteries()
	p.veins()
	return p
}

func native() *phantom {
	p := &phantom{
		high: 172, artery: 42, vein: 42, portal: 42, kidney: 32, liver: 58, spleen: 48, noise: 9, split: 50, bowel: 60,
	}
	p.arteries()
	p.veins()
	return p
}

// altered has a different change in each of several arteries.
func altered() *phantom {
	p := arterial()
	p.low, p.split = 80, 50
	p.change("renalRight", func(v *pipe) { v.middle, v.at, v.wide = -2.05, 0.45, 4 })
	p.change("renalLeft", func(v *pipe) { v.ra, v.rb, v.clot = 4.2, 4, 6 })
	p.change("splenic", func(v *pipe) { v.stopFrom, v.stopTo = 0.5, 0.7 })
	p.pipes = append(p.pipes, pipe{name: "accessory", a: Vec{-1, -10, 90}, b: Vec{-19, 0, 91}, ra: 2, rb: 2, hu: p.artery},
		pipe{name: "accessory", a: Vec{-19, 0, 91}, b: Vec{-58, -10, 94}, ra: 2, rb: 1.9, hu: p.artery})
	for i := range p.pipes {
		if p.pipes[i].name == "sma" {
			p.pipes[i].calcium = 0.7
			break
		}
	}
	return p
}

// legs reaches down to the heads of the femurs.
func legs() *phantom {
	p := arterial()
	p.low, p.high, p.heads = -130, 128, true
	for _, side := range []float64{-1, 1} {
		aside := 8 * min(0, side) // away from the spine
		p.add("internal", p.artery, 3.4, 0.6, Vec{aortaX + side*25, -11, 6}, Vec{aortaX + side*26 + aside, 10, -26}, Vec{aortaX + side*26 + aside, 26, -70})
	}
	return p
}

// radius is that of the lumen a part of the way along.
func (v *pipe) radius(t float64) float64 {
	r := v.ra + (v.rb-v.ra)*t
	if v.middle != 0 {
		d := (t - v.at) * distance(v.a, v.b) / v.wide
		r += v.middle * math.Exp(-d*d)
	}
	return r
}

// value is the density a vessel has at a place.
func (v *pipe) value(p Vec) (float64, bool) {
	most := max(v.ra, v.rb) + max(0, v.middle) + 2*drawnWall
	for axis := range p {
		if p[axis] < min(v.a[axis], v.b[axis])-most || p[axis] > max(v.a[axis], v.b[axis])+most {
			return 0, false
		}
	}
	d := trunk.Minus(v.b, v.a)
	t := max(0, min(1, trunk.Dot(trunk.Minus(p, v.a), d)/trunk.Dot(d, d)))
	away, r := distance(p, trunk.Along(v.a, d, t)), v.radius(t)
	switch {
	case away > r+drawnWall && (v.calcium == 0 || away > r+1.6):
		return 0, false
	case v.calcium > 0 && t*trunk.Length(d) < 14 && away > r && v.around(p, d) <= v.calcium:
		return 1100, true
	case v.clot > 0 && math.Hypot(away/1.9, (t-0.5)*trunk.Length(d)/v.clot) < 1:
		return 45, true
	case away > r || t > v.stopFrom && t < v.stopTo:
		return softHu, true
	}
	return v.hu, true
}

// around is 0 on one side of a vessel and 1 on the other.
func (v *pipe) around(p, d Vec) float64 {
	u, w := axes(unit(d))
	from := trunk.Minus(p, v.a)
	return math.Abs(math.Atan2(trunk.Dot(from, w), trunk.Dot(from, u))) / math.Pi
}

func (p *phantom) value(at Vec) float64 {
	body := math.Hypot(at[0]/104, at[1]/78)
	if body > 1 {
		return -1000
	}
	if p.extra != nil {
		if hu, ok := p.extra(at); ok {
			return hu
		}
	}
	if hu, ok := p.bone(at); ok {
		return hu
	}
	if hu, ok := p.blood(at); ok {
		return hu
	}
	return p.around(at, body)
}

func (p *phantom) bone(at Vec) (float64, bool) {
	x, y, z := at[0], at[1], at[2]
	r := math.Hypot(x/23, (y-20)/17)
	disc := math.Mod(z+360, 36) < 9
	switch {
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
	case z > 2 && z < 22 && x > 38 && x < 64 && math.Abs(y+12) < 6: // it touches the left iliac artery
		if x < 40 || x > 62 || math.Abs(y+12) > 4 {
			return 550, true
		}
		return 220, true
	}
	if p.heads {
		if d := distance(Vec{math.Abs(x), y, z}, Vec{78, 14, p.low + 28}); d < 20 {
			if d > 18 {
				return 600, true
			}
			return 260, true
		}
	}
	return 0, false
}

// cava is the middle of the vena cava.
func cava(z float64) (x, y float64) {
	down := max(0, 60-z)
	return -19 - 0.33*down, -16 + 0.2*down
}

func (p *phantom) iliacs(at Vec) (float64, bool) {
	below := p.split - at[2]
	for _, side := range [2]float64{-1, 1} {
		offset := 5.5 + 0.45*min(below, 60) + 0.25*max(0, below-60)
		wide := 6.5
		if side > 0 {
			d := (below - 22) / 8
			wide += p.bulge * math.Exp(-d*d)
		}
		if r := math.Hypot((at[0]-aortaX-side*offset)*0.91, at[1]-aortaY); r < wide {
			if r > wide-drawnWall {
				return softHu, true
			}
			return p.artery, true
		}
	}
	return 0, false
}

func (p *phantom) blood(at Vec) (float64, bool) {
	inside := false
	hu := 0.0
	see := func(v float64, ok bool) {
		if ok && (!inside || math.Abs(v-softHu) > math.Abs(hu-softHu)) {
			inside, hu = true, v
		}
	}
	for i := range p.pipes {
		see(p.pipes[i].value(at))
	}
	if at[2] < p.split {
		see(p.iliacs(at))
	} else if r := math.Hypot(at[0]-aortaX, at[1]-aortaY); r < 11 {
		if r < 9.8 {
			return p.artery, true
		}
		see(softHu, true)
	}
	if x, y := cava(at[2]); at[2] > 36 && math.Hypot((at[0]-x)/9.5, (at[1]-y)/7.5) < 1 {
		return p.vein, true
	}
	return hu, inside
}

func holds(at, centre, radius Vec) bool {
	var sum float64
	for axis := range at {
		d := (at[axis] - centre[axis]) / radius[axis]
		sum += d * d
	}
	return sum <= 1
}

// The organs, as centre and radii.
var (
	drawnLeftKidney  = [2]Vec{{72, -14, 106}, {17, 17, 34}}
	drawnRightKidney = [2]Vec{{-72, -12, 108}, {17, 17, 34}}
	drawnLiver       = [2]Vec{{-68, -38, 160}, {34, 28, 26}}
	drawnSpleen      = [2]Vec{{88, 0, 150}, {13, 22, 22}}
)

func (p *phantom) around(at Vec, body float64) float64 {
	x, y, z := at[0], at[1], at[2]
	for _, k := range [2][2]Vec{drawnLeftKidney, drawnRightKidney} {
		if p.pelvis > 0 && holds(at, trunk.Along(k[0], Vec{-math.Copysign(1, k[0][0])}, 6), Vec{6, 6, 12}) {
			return p.pelvis
		}
		if holds(at, k[0], k[1]) {
			return p.kidney
		}
	}
	switch {
	case holds(at, drawnLiver[0], drawnLiver[1]):
		return p.liver
	case holds(at, drawnSpleen[0], drawnSpleen[1]):
		return p.spleen
	case math.Hypot(x+36, y+52) < 11 && math.Abs(z-92) < 16, math.Hypot(x-44, y+50) < 12 && math.Abs(z-60) < 25:
		return p.bowel
	case body > 0.92:
		return fatHu
	case body > 0.84, y > 40, math.Hypot((math.Abs(x)-46)/15, (y-24)/15) < 1:
		return softHu
	}
	return fatHu
}

// mask is a drawn organ as a mask of a series.
func mask(s Series, organ [2]Vec) *segment.Mask {
	g, err := trunk.NewGeometry(s)
	if err != nil {
		panic(err)
	}
	m, _ := segment.NewMask(s.Dims)
	for slice := range s.Dims.Slices {
		for row := range s.Dims.Rows {
			for column := range s.Dims.Columns {
				if holds(g.Place(float64(slice), float64(row), float64(column)), organ[0], organ[1]) {
					m.Add(slice, segment.Run{Row: row, Start: column, End: column + 1})
				}
			}
		}
	}
	return m
}

func organs(s Series) Organs {
	return Organs{LeftKidney: mask(s, drawnLeftKidney), RightKidney: mask(s, drawnRightKidney), Liver: mask(s, drawnLiver), Spleen: mask(s, drawnSpleen)}
}

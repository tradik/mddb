package bowel

import (
	"context"
	"math"
	"math/rand/v2"
	"sync"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// tube is a drawn loop of bowel around a line.
type tube struct {
	line   []Vec
	radius func(s float64) float64
	wall   float64
	// level is the height above which the lumen holds gas, against gravity. Below it
	// is fluid. +inf fills all with fluid, -inf all with gas.
	level float64
	// fluidHu is the value below the level, 0 for water with some protein.
	fluidHu float64
	low     Vec
	high    Vec
}

const (
	airHu, wallHu, juiceHu = -1000.0, 45.0, 15.0
)

func even(r float64) func(float64) float64 { return func(float64) float64 { return r } }

// haustra narrow the lumen every 30 mm.
func haustra(r float64) func(float64) float64 {
	return func(s float64) float64 { return r * (1 + 0.2*math.Cos(2*math.Pi*s/30)) }
}

// near is the distance to the line, and the way along it to there.
func (t *tube) near(p Vec) (d, s float64) {
	d = math.Inf(1)
	at := 0.0
	for i := 1; i < len(t.line); i++ {
		a, way := t.line[i-1], trunk.Minus(t.line[i], t.line[i-1])
		long := trunk.Length(way)
		k := max(0, min(1, trunk.Dot(trunk.Minus(p, a), way)/(long*long)))
		if off := trunk.Length(trunk.Minus(p, trunk.Along(a, way, k))); off < d {
			d, s = off, at+k*long
		}
		at += long
	}
	return d, s
}

// ball is a drawn part with one value.
type ball struct {
	bodyphantom.Ball
	hu float64
}

// edge is how far a place lies inside a ball, about in mm.
func (b *ball) edge(p Vec) float64 {
	sum := 0.0
	for i := range p {
		d := (p[i] - b.Centre[i]) / b.Radius[i]
		sum += d * d
	}
	return (1 - math.Sqrt(sum)) * min(b.Radius[0], b.Radius[1], b.Radius[2])
}

// far reports whether a place lies more than some mm outside the ball, by its
// height and its side.
func (b *ball) far(p Vec, mm float64) bool {
	part := 1 + mm/min(b.Radius[0], b.Radius[1], b.Radius[2])
	return math.Abs(p[2]-b.Centre[2]) > b.Radius[2]*part || math.Abs(p[0]-b.Centre[0]) > b.Radius[0]*part
}

// phantom is a trunk with bowel. The trunk is that of package bodyphantom.
type phantom struct {
	body  *bodyphantom.Body
	lying bodyphantom.Lying
	// up points against gravity.
	up    Vec
	tubes []*tube
	balls []ball // drawn over the trunk and below the tubes
	over  []ball // drawn over all
	voxel segment.Spacing
	from  Vec
	to    Vec
	noise float64
	field float64 // radius of the scanned field, 0 for all
}

func at(x, y, z float64) Vec { return Vec{x, y, z} }

func ballAt(x, y, z, rx, ry, rz, hu float64) ball {
	return ball{bodyphantom.Ball{Centre: at(x, y, z), Radius: at(rx, ry, rz)}, hu}
}

var (
	liverBall  = ballAt(-72, 5, 78, 52, 60, 26, 58)
	spleenBall = ballAt(95, 25, 78, 25, 32, 24, 52)
)

const (
	colonRadius, colonWall = 19.0, 2.5
	smallRadius            = 10.0
)

// colonLine is a frame along the sides and in front.
func colonLine() []Vec {
	return []Vec{
		at(-104, 0, -62), at(-104, 0, 8), at(-98, -10, 24), at(-82, -30, 32), at(-60, -48, 34), at(0, -58, 34),
		at(60, -48, 34), at(82, -30, 32), at(98, -10, 24), at(104, 0, 8), at(104, 0, -70),
	}
}

// normal is an adult with gas in the colon, stomach and rectum, and small bowel
// with gas, with fluid and collapsed.
func normal() *phantom {
	b := bodyphantom.New()
	b.HalfWide, b.HalfDeep, b.LungZ = 172, 126, 100
	b.Kidneys = []bodyphantom.Ball{{Centre: at(72, 40, 40), Radius: at(22, 22, 45)}, {Centre: at(-72, 40, 40), Radius: at(22, 22, 45)}}
	return &phantom{
		body: b, lying: bodyphantom.Supine, up: at(0, -1, 0), noise: 10,
		voxel: segment.Spacing{Slice: 2, Row: 2, Column: 2}, from: at(-178, -132, -124), to: at(178, 132, 116),
		balls: []ball{
			liverBall, spleenBall,
			ballAt(-116, 0, -112, 14, 70, 34, 500), ballAt(116, 0, -112, 14, 70, 34, 500), // hip bones
		},
		tubes: []*tube{
			{line: colonLine(), radius: haustra(colonRadius), wall: colonWall, level: math.Inf(-1)},
			{line: []Vec{at(14, -22, 72), at(44, -14, 78)}, radius: even(20), wall: 4, level: 10},
			{line: []Vec{at(0, 12, -118), at(0, 8, -96)}, radius: even(15), wall: 3, level: math.Inf(-1)},
			{line: []Vec{at(-50, -40, -4), at(48, -44, -8)}, radius: even(smallRadius), wall: 2, level: math.Inf(-1)},
			{line: []Vec{at(-45, -46, -34), at(45, -46, -36)}, radius: even(smallRadius), wall: 2, level: math.Inf(1)},
			{line: []Vec{at(-45, -30, -62), at(45, -30, -60)}, radius: even(3), wall: 3, level: math.Inf(1)},
		},
	}
}

var density = map[int]float64{
	bodyphantom.Air: airHu, bodyphantom.Skin: 40, bodyphantom.SubcutaneousFat: -105, bodyphantom.VisceralFat: -100, bodyphantom.Muscle: 50,
	bodyphantom.Bone: 600, bodyphantom.Organ: 32, bodyphantom.Lung: -850,
}

func mix(inside, beyond, edge, voxel float64) float64 {
	part := max(0, min(1, edge/voxel+0.5))
	return part*inside + (1-part)*beyond
}

// value is that of the place, with borders as wide as a voxel.
func (ph *phantom) value(p Vec) float64 {
	hu := density[ph.body.Tissue(p)]
	mm := ph.voxel.Row
	for i := range ph.balls {
		if ph.balls[i].far(p, mm) {
			continue
		}
		if e := ph.balls[i].edge(p); e > -mm {
			hu = mix(ph.balls[i].hu, hu, e, mm)
		}
	}
	for _, t := range ph.tubes {
		if p[0] < t.low[0] || p[1] < t.low[1] || p[2] < t.low[2] || p[0] > t.high[0] || p[1] > t.high[1] || p[2] > t.high[2] {
			continue
		}
		d, s := t.near(p)
		r := t.radius(s)
		if d > r+t.wall+mm {
			continue
		}
		fluidHu := t.fluidHu
		if fluidHu == 0 {
			fluidHu = juiceHu
		}
		content := mix(airHu, fluidHu, trunk.Dot(p, ph.up)-t.level, mm)
		if math.IsInf(t.level, 0) {
			content = fluidHu
			if t.level < 0 {
				content = airHu
			}
		}
		hu = mix(content, mix(wallHu, hu, r+t.wall-d, mm), r-d, mm)
	}
	for i := range ph.over {
		if ph.over[i].far(p, mm) {
			continue
		}
		if e := ph.over[i].edge(p); e > -mm {
			hu = mix(ph.over[i].hu, hu, e, mm)
		}
	}
	return hu
}

// scan draws the phantom as a series.
func (ph *phantom) scan() Series {
	for _, t := range ph.tubes {
		inf := math.Inf(1)
		t.low, t.high = at(inf, inf, inf), at(-inf, -inf, -inf)
		most := 0.0
		for s := 0.0; s < 400; s++ {
			most = max(most, t.radius(s))
		}
		for _, p := range t.line {
			for axis := range p {
				t.low[axis], t.high[axis] = min(t.low[axis], p[axis]-most-t.wall-3), max(t.high[axis], p[axis]+most+t.wall+3)
			}
		}
	}
	d := ph.lying
	s := Series{Modality: "CT", Spacing: ph.voxel, SliceThicknessMm: ph.voxel.Slice, RowDirection: d[0], ColumnDirection: d[1], SliceDirection: d[2]}
	sides := [3]float64{ph.voxel.Column, ph.voxel.Row, ph.voxel.Slice}
	var n [3]int
	s.Origin = ph.from
	for axis := range 3 {
		for i := range 3 {
			switch {
			case d[axis][i] > 0:
				n[axis] = int((ph.to[i] - ph.from[i]) / sides[axis])
			case d[axis][i] < 0:
				n[axis] = int((ph.to[i] - ph.from[i]) / sides[axis])
				s.Origin[i] = ph.to[i]
			}
		}
	}
	s.Dims = segment.Dims{Slices: n[2], Rows: n[1], Columns: n[0]}
	m := &bodyphantom.Memory{Dims: s.Dims, FailAt: -1, Values: make([]int16, n[0]*n[1]*n[2])}
	var group sync.WaitGroup
	for slice := range n[2] {
		group.Add(1)
		go func() {
			defer group.Done()
			random := rand.New(rand.NewPCG(7, uint64(slice))) // #nosec G404,G115 -- noise of a drawn picture that is always the same
			for row := range n[1] {
				for column := range n[0] {
					p := trunk.Along(trunk.Along(trunk.Along(s.Origin, d[2], float64(slice)*sides[2]), d[1], float64(row)*sides[1]), d[0], float64(column)*sides[0])
					v := ph.value(p) + ph.noise*random.NormFloat64()
					if ph.field > 0 && math.Hypot(p[0], p[1]) > ph.field {
						v = -1024
					}
					m.Values[(slice*n[1]+row)*n[0]+column] = int16(math.Round(max(-1024, v)))
				}
			}
		}()
	}
	group.Wait()
	s.Reader = m
	return s
}

func inBall(b ball) func(Vec) bool { return func(p Vec) bool { return b.edge(p) >= 0 } }

// analysed runs Analyse with the masks of liver and spleen.
func (ph *phantom) analysed(position string, opts Options) (*Bowel, error) {
	s := ph.scan()
	return Analyse(context.Background(), Input{
		Series: s, PatientPosition: position, Liver: bodyphantom.MaskOf(s, inBall(liverBall)), Spleen: bodyphantom.MaskOf(s, inBall(spleenBall)),
		Spine: bodyphantom.Levels(0, "L2", "L3", "L4"),
	}, opts)
}

func mustAnalyse(t *testing.T, ph *phantom, position string) *Bowel {
	t.Helper()
	b, err := ph.analysed(position, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func holds(v Value, truth float64) bool {
	return v.Uncertainty.Low <= truth && truth <= v.Uncertainty.High
}

func kindsOf(b *Bowel) map[string]int {
	out := map[string]int{}
	for _, p := range b.PlacesToReview {
		out[p.Kind]++
	}
	return out
}

func classed(b *Bowel, class string) (out []Segment) {
	for _, s := range b.Segments {
		if s.Class == class {
			out = append(out, s)
		}
	}
	return out
}

package entheses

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

const (
	airHu, fatHu, muscleHu, boneHu, calciumHu = -1000.0, -105.0, 50.0, 600.0, 700.0
)

// capsule is a drawn rod with round ends; a ball when both ends are the same.
type capsule struct {
	a, b Vec
	mm   float64
	hu   float64
}

// far is how far outside a place lies that is not near.
const far = -9.0

func (c *capsule) edge(p Vec) float64 {
	for axis := range p { // most of the drawing is far from any one rod
		if beyond := c.mm + 2; p[axis] < min(c.a[axis], c.b[axis])-beyond || p[axis] > max(c.a[axis], c.b[axis])+beyond {
			return far
		}
	}
	way, off := trunk.Minus(c.b, c.a), trunk.Minus(p, c.a)
	k := 0.0
	if long := trunk.Dot(way, way); long > 0 {
		k = max(0, min(1, trunk.Dot(off, way)/long))
	}
	return c.mm - trunk.Length(trunk.Along(off, way, -k))
}

func ball(at Vec, mm, hu float64) capsule { return capsule{at, at, mm, hu} }

// The middles of the drawn femoral heads lie at x = ±headX, y = 0, z = 0.
const (
	headX, muscleRadius = 90.0, 22.0
	crestTop            = 160.0
)

// pelvicBones are those of the left side, over two muscles.
var pelvicBones = []capsule{
	{Vec{62, -45, 25}, Vec{62, -40, 130}, muscleRadius, muscleHu}, // iliopsoas
	{Vec{150, 40, -60}, Vec{150, 40, 60}, 22, muscleHu},           // gluteal muscles
	ball(Vec{headX, 0, 0}, 24, boneHu),
	{Vec{headX, 0, 0}, Vec{135, 15, -12}, 12, boneHu},  // neck
	ball(Vec{140, 15, -15}, 16, boneHu),                // greater trochanter
	{Vec{126, 12, -20}, Vec{122, 10, -95}, 13, boneHu}, // shaft
	ball(Vec{109, 24, -52}, 8, boneHu),                 // lesser trochanter
	ball(Vec{92, 0, 32}, 13, boneHu),                   // roof of the joint
	ball(Vec{95, -30, 38}, 7, boneHu),                  // lower spine
	{Vec{72, 22, 20}, Vec{62, 45, -45}, 12, boneHu},    // ischium
	{Vec{68, -12, 5}, Vec{0, -45, -10}, 8, boneHu},     // pubis
}

// phantom is a pelvis with what the tests add.
type phantom struct {
	low, high float64
	noise     float64
	voxel     segment.Spacing
	thick     float64
	// more is drawn over the bones, muscles under them.
	more, muscles []capsule
	noWing        bool
	contrast      *bool
	vessels       []Vessel
}

func normal() *phantom {
	return &phantom{low: -90, high: 176, noise: 8, voxel: segment.Spacing{Slice: 2, Row: 1.5, Column: 1.5}, thick: 2, contrast: new(false)}
}

// wing is how far a place lies inside the iliac wing, a leaning plate.
func wing(x, y, z float64) float64 {
	if z < 28 || z > crestTop+3 {
		return far
	}
	front := -60 + 0.6*math.Abs(z-80)
	// From the front end at the side to the back near the middle.
	const dx, dy = -0.45, 0.893
	along := (x-105)*dx + (y+60)*dy
	off := math.Abs((x-105)*dy - (y+60)*dx)
	return min(3.5-off, along-(front+60)/dy, 130-along, crestTop-z)
}

func mix(inside, beyond, edge, voxel float64) float64 {
	part := max(0, min(1, edge/voxel+0.5))
	return part*inside + (1-part)*beyond
}

func (ph *phantom) value(p Vec) float64 {
	const soft = 1.5
	body := (1 - math.Hypot(p[0]/185, p[1]/115)) * 115
	if body < -1 {
		return airHu
	}
	hu := fatHu
	draw := func(c *capsule, at Vec) {
		if e := c.edge(at); e > -soft {
			hu = mix(c.hu, hu, e, soft)
		}
	}
	side := Vec{math.Abs(p[0]), p[1], p[2]}
	if body < 8 {
		hu = muscleHu // a wall of the trunk
	}
	for i := range ph.muscles {
		draw(&ph.muscles[i], p)
	}
	for i := range pelvicBones {
		draw(&pelvicBones[i], side)
	}
	if e := wing(side[0], side[1], side[2]); !ph.noWing && e > -soft {
		hu = mix(boneHu, hu, e, soft)
	}
	for i := range ph.more {
		draw(&ph.more[i], p)
	}
	return hu
}

func (ph *phantom) scan() Series {
	low := Vec{-190, -120, ph.low}
	n := func(axis int, high, mm float64) int { return int((high - low[axis]) / mm) }
	s := Series{
		Modality: "CT", Spacing: ph.voxel, SliceThicknessMm: ph.thick, Origin: low, RowDirection: Vec{1, 0, 0}, ColumnDirection: Vec{0, 1, 0}, SliceDirection: Vec{0, 0, 1},
		Dims: segment.Dims{Slices: n(2, ph.high, ph.voxel.Slice), Rows: n(1, 120, ph.voxel.Row), Columns: n(0, 190, ph.voxel.Column)},
	}
	m := &bodyphantom.Memory{Dims: s.Dims, FailAt: -1, Values: make([]int16, s.Dims.Slices*s.Dims.Rows*s.Dims.Columns)}
	var group sync.WaitGroup
	for slice := range s.Dims.Slices {
		group.Go(func() {
			random := rand.New(rand.NewPCG(3, uint64(slice))) // #nosec G404,G115 -- noise of a drawn picture that is always the same
			i := slice * s.Dims.Rows * s.Dims.Columns
			for row := range s.Dims.Rows {
				for column := range s.Dims.Columns {
					p := Vec{low[0] + float64(column)*ph.voxel.Column, low[1] + float64(row)*ph.voxel.Row, low[2] + float64(slice)*ph.voxel.Slice}
					m.Values[i] = int16(math.Round(max(-1024, ph.value(p)+ph.noise*random.NormFloat64())))
					i++
				}
			}
		})
	}
	group.Wait()
	s.Reader = m
	return s
}

// analysed looks in cells of mm.
func (ph *phantom) analysed(t *testing.T, mm float64) *Entheses {
	t.Helper()
	out, err := Analyse(context.Background(), Input{Series: ph.scan(), Vessels: ph.vessels, ContrastAgent: ph.contrast}, Options{cellMm: mm})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func holds(v *Value, truth float64) bool {
	return v != nil && v.Uncertainty.Low <= truth && truth <= v.Uncertainty.High
}

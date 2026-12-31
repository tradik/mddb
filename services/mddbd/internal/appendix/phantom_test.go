package appendix

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/bowel"
	"mddb/internal/segment"
)

const (
	airHu, fatHu, softHu, juiceHu, stoneHu = -1000.0, -105.0, 45.0, 10.0, 900.0
)

// pipe is a drawn tube around a line, closed at both ends.
type pipe struct {
	line        []Vec
	inner, wall float64
	content     float64
}

func (t *pipe) distance(p Vec) float64 {
	d := math.Inf(1)
	for i := 1; i < len(t.line); i++ {
		a, way := t.line[i-1], trunk.Minus(t.line[i], t.line[i-1])
		k := max(0, min(1, trunk.Dot(trunk.Minus(p, a), way)/trunk.Dot(way, way)))
		d = min(d, trunk.Length(trunk.Minus(p, trunk.Along(a, way, k))))
	}
	return d
}

// ball is a drawn ball of one value.
type ball struct {
	at Vec
	mm float64
	hu float64
}

// phantom is a part of the right lower abdomen: fat with a caecum full of gas, and
// what the tests add.
type phantom struct {
	pipes []*pipe
	balls []ball // over the pipes
	under *pipe  // below the others
	voxel segment.Spacing
	thick float64
	low   Vec
	high  Vec
	noise float64
	// base is the value of what lies between.
	base     float64
	contrast *bool
	names    []string
}

const (
	caecumX, caecumEnd  = -85.0, 0.0
	caecumMm, caecumRim = 20.0, 2.5
	tubeInner, tubeWall = 2.0, 1.6
)

// course leaves the lower end of the caecum and runs to the middle and down.
func course() []Vec {
	return []Vec{{caecumX, 0, caecumEnd - 18}, {caecumX + 4, 0, caecumEnd - 32}, {caecumX + 25, -6, caecumEnd - 42}, {caecumX + 48, -10, caecumEnd - 46}}
}

// normal has an appendix with fluid in it.
func normal() *phantom {
	return &phantom{
		voxel: segment.Spacing{Slice: 1.5, Row: 1, Column: 1}, thick: 1.5, low: Vec{-135, -50, -76}, high: Vec{-10, 45, 62}, noise: 8, base: fatHu,
		pipes: []*pipe{
			{[]Vec{{caecumX, 0, caecumEnd}, {caecumX, 0, 80}}, caecumMm, caecumRim, airHu},
			{course(), tubeInner, tubeWall, juiceHu},
		},
		contrast: new(true), names: []string{"L5"},
	}
}

func mix(inside, beyond, edge, voxel float64) float64 {
	part := max(0, min(1, edge/voxel+0.5))
	return part*inside + (1-part)*beyond
}

func (ph *phantom) value(p Vec) float64 {
	hu, mm := ph.base, ph.voxel.Row
	if ph.under != nil {
		hu = mix(ph.under.content, hu, ph.under.inner-ph.under.distance(p), mm)
	}
	for _, wall := range [2]bool{true, false} { // content last, so that the lumens join
		for _, t := range ph.pipes {
			d := t.distance(p)
			if edge := t.inner + t.wall - d; wall && edge > -mm {
				hu = mix(softHu, hu, edge, mm)
			} else if edge := t.inner - d; !wall && edge > -mm {
				hu = mix(t.content, hu, edge, mm)
			}
		}
	}
	for _, b := range ph.balls {
		if edge := b.mm - trunk.Length(trunk.Minus(p, b.at)); edge > -mm {
			hu = mix(b.hu, hu, edge, mm)
		}
	}
	return hu
}

func (ph *phantom) scan() Series {
	n := func(axis int, mm float64) int { return int((ph.high[axis] - ph.low[axis]) / mm) }
	s := Series{
		Modality: "CT", Spacing: ph.voxel, SliceThicknessMm: ph.thick, Origin: ph.low, RowDirection: Vec{1, 0, 0}, ColumnDirection: Vec{0, 1, 0}, SliceDirection: Vec{0, 0, 1},
		Dims: segment.Dims{Slices: n(2, ph.voxel.Slice), Rows: n(1, ph.voxel.Row), Columns: n(0, ph.voxel.Column)},
	}
	m := &bodyphantom.Memory{Dims: s.Dims, FailAt: -1, Values: make([]int16, s.Dims.Slices*s.Dims.Rows*s.Dims.Columns)}
	random := rand.New(rand.NewPCG(3, 5)) // #nosec G404 -- noise of a drawn picture that is always the same
	i := 0
	for slice := range s.Dims.Slices {
		for row := range s.Dims.Rows {
			for column := range s.Dims.Columns {
				p := Vec{ph.low[0] + float64(column)*ph.voxel.Column, ph.low[1] + float64(row)*ph.voxel.Row, ph.low[2] + float64(slice)*ph.voxel.Slice}
				m.Values[i] = int16(math.Round(max(-1024, ph.value(p)+ph.noise*random.NormFloat64())))
				i++
			}
		}
	}
	s.Reader = m
	return s
}

// known is what the bowel analysis says about the phantom.
func known() *bowel.Bowel {
	reference := measured.New(fatHu, 0, measured.Even("noise of the scan", 2))
	b := &bowel.Bowel{FatHu: fatHu, SoftTissueHu: softHu, Divide: bowel.Divide{ZMm: 200}, Fat: bowel.Fat{ReferenceHu: &reference}}
	large := bowel.Segment{Class: bowel.ClassLarge}
	for z := 10.0; z < 60; z += 10 {
		large.Centreline = append(large.Centreline, bowel.Station{Place: Place{Mm: Vec{caecumX, 0, z}}})
	}
	b.Segments = []bowel.Segment{{Class: bowel.ClassSmall, Centreline: large.Centreline[:1]}, large}
	return b
}

func (ph *phantom) input() Input {
	in := Input{Series: ph.scan(), Bowel: known(), ContrastAgent: ph.contrast}
	in.Spine = bodyphantom.Levels(30, ph.names...)
	in.Spine.LabelsCertain = true
	in.Spine.Centreline = []Place{{Mm: Vec{0, 60, 0}}, {Mm: Vec{0, 60, 50}}}
	return in
}

func (ph *phantom) analysed(t *testing.T, opts Options) *Appendix {
	t.Helper()
	out, err := Analyse(context.Background(), ph.input(), opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func holds(v *Value, truth float64) bool {
	return v != nil && v.Uncertainty.Low <= truth && truth <= v.Uncertainty.High
}

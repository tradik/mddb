package bodycomp

import (
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/cells"
	"mddb/internal/spine"
)

// A shallow hollow of the outer side stays outside, an open ring is filled.
func TestFillOpen(t *testing.T) {
	g := &cells.Grid{NX: 100, NY: 100, NZ: 1, Size: [3]float64{1, 1, 5}}
	set := make([]bool, g.Count())
	for i := range set {
		x, y, _ := g.Place(i)
		in := x >= 5 && x < 95 && y >= 5 && y < 95
		belly := x > 15 && x < 85 && y > 15 && y < 85
		gap := y <= 15 && x > 40 && x < 60
		groove := y > 88 && x > 40 && x < 60
		set[i] = in && !belly && !gap && !groove
	}
	fillOpen(g, set)
	if !set[g.Index(50, 50, 0)] || !set[g.Index(50, 10, 0)] || set[g.Index(50, 92, 0)] || set[g.Index(2, 2, 0)] {
		t.Error("the ring is filled at the wrong places")
	}
	if len(hull(nil)) != 0 || hullLength([][2]float64{{0, 0}, {3, 0}, {3, 4}, {1, 1}}) != 12 {
		t.Error("the hull is wrong")
	}
}

// Slices above the head or beyond the table hold nothing and change nothing.
func TestEmptyPlanes(t *testing.T) {
	p := bodyphantom.New()
	p.Low, p.High = -40, 40
	in := scan(p, bodyphantom.Supine)
	in.Spine = nil
	m := in.Series.Reader.(*bodyphantom.Memory)
	size := m.Dims.Rows * m.Dims.Columns
	for i := 12 * size; i < len(m.Values); i++ {
		m.Values[i] = -1000
	}
	b := analysed(t, in)
	if b.Totals.UpperZMm > 25 || b.Profile[0].ZMm > 25 {
		t.Errorf("totals up to %.0f, profile from %.0f", b.Totals.UpperZMm, b.Profile[0].ZMm)
	}
}

// Only a vertebra with a certain name inside the abdomen gives the level.
func TestVertebraLevel(t *testing.T) {
	s := &spine.Spine{LabelsCertain: true, Vertebrae: []spine.Vertebra{{Label: "L2"}, {Label: "L3"}}}
	s.Vertebrae[1].Centre.Mm[2] = 20
	in := &Input{Spine: s}
	if z, ok := vertebraLevel(in, "L3", 0, 50); !ok || z != 20 {
		t.Errorf("L3 is found at %v, %v", z, ok)
	}
	if _, ok := vertebraLevel(in, "L3", 30, 50); ok {
		t.Error("a vertebra outside the abdomen gives the level")
	}
	s.LabelsCertain = false
	if _, ok := vertebraLevel(in, "L3", 0, 50); ok {
		t.Error("a name that is not certain gives the level")
	}
}

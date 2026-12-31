package novelty

import (
	"errors"
	"reflect"
	"testing"

	"mddb/internal/register"
)

// ofModel is a row of places whose vectors are all alike but one.
func ofModel(name string, places, odd int) *Set {
	s := &Set{Count: [3]int{places, 1, 1}, Space: &Space{Name: name, StepMm: 20, CubeMm: 20, Whole: []float32{1, 2}}}
	for i := range places {
		v := []float32{float32(i % 2), 1}
		if i == odd {
			v = []float32{90, -90}
		}
		s.Patches = append(s.Patches, Patch{At: [3]int{i, 0, 0}, Vector: v})
	}
	return s
}

func TestVectorsOfAModel(t *testing.T) {
	q, prior := ofModel("a", 60, 30), ofModel("a", 60, -1)
	if q.StepMm() != 20 || q.CubeMm() != 20 || q.Centre(3) != (register.Vec{60, 0, 0}) {
		t.Errorf("%g %g %v", q.StepMm(), q.CubeMm(), q.Centre(3))
	}
	self, err := Self(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	// Places next to each other do not overlap, and those of the prior are
	// within 1.75 steps. A model's vectors are never mirrored.
	move := register.Identity()
	score, err := Compare(t.Context(), q, []Reference{{Set: prior, ToQuery: &move, Mirrored: true}})
	if err != nil {
		t.Fatal(err)
	}
	if r := Regions(q, []Score{self, score}, 5); len(r) != 1 || r[0].Patch != 30 || r[0].VolumeMl != 8 || r[0].High[0]-r[0].Low[0] != 20 || len(r[0].Flagged) != 2 {
		t.Errorf("%+v", r)
	}
	if usual, err := LeaveOneOut(t.Context(), []Reference{{Set: prior}, {Set: ofModel("a", 60, -1)}}); err != nil || len(usual) != 120 {
		t.Errorf("%d %v", len(usual), err)
	}
	if d, ok := q.WholeDistance(prior); !ok || d != 0 {
		t.Errorf("%g %v", d, ok)
	}
}

func TestSpacesAreNotMixed(t *testing.T) {
	q, builtin := ofModel("a", 50, -1), &Set{Patches: []Patch{{Vector: make([]float32, Dims)}}}
	for name, pair := range map[string][2]*Set{"another model": {q, ofModel("b", 50, -1)}, "the server's": {q, builtin}, "a model's": {builtin, q}} {
		if _, err := Compare(t.Context(), pair[0], []Reference{{Set: pair[1]}}); !errors.Is(err, ErrSpace) {
			t.Errorf("%s: %v", name, err)
		}
		if found := Similar(pair[0], 0, []Reference{{Set: pair[1]}}, 5); len(found) != 0 {
			t.Errorf("%s: %+v", name, found)
		}
		if _, ok := pair[0].WholeDistance(pair[1]); ok {
			t.Errorf("%s: the wholes were compared", name)
		}
	}
	if !builtin.SameSpace(&Set{}) || builtin.StepMm() != StepMm || builtin.CubeMm() != CubeMm {
		t.Error("the vectors of the server have a space of their own")
	}
}

func TestEncodingOfASpace(t *testing.T) {
	want := ofModel("a\n1\n2", 3, -1)
	want.Origin = register.Vec{1, -2, 3.5}
	data := want.EncodeSpace(2)
	got, err := DecodeSpace(data)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	bare := ofModel("a", 1, -1)
	bare.Space.Whole = nil
	if got, err := DecodeSpace(bare.EncodeSpace(2)); err != nil || !reflect.DeepEqual(got, bare) {
		t.Errorf("%+v %v", got, err)
	}
	const head = 4 + 2 + 2 + 4 + 4 + 16 + 24 + 6 + 2
	for name, change := range map[string]func([]byte) []byte{
		"nothing":         func([]byte) []byte { return nil },
		"cut":             func(b []byte) []byte { return b[:len(b)-1] },
		"other":           func(b []byte) []byte { b[0] = 'X'; return b },
		"another version": func(b []byte) []byte { b[4] = 9; return b },
		"no step":         func(b []byte) []byte { copy(b[16:24], make([]byte, 8)); return b },
		"endless step":    func(b []byte) []byte { copy(b[16:24], []byte{0, 0, 0, 0, 0, 0, 0xf0, 0x7f}); return b },
		"whole":           func(b []byte) []byte { copy(b[head+5:], []byte{0, 0, 0x80, 0x7f}); return b },
		"a place outside": func(b []byte) []byte { b[head+5+8] = 200; return b },
		"no number":       func(b []byte) []byte { copy(b[head+5+8+6:], []byte{0, 0, 0xc0, 0x7f}); return b },
	} {
		if _, err := DecodeSpace(change(want.EncodeSpace(2))); !errors.Is(err, ErrEncoding) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

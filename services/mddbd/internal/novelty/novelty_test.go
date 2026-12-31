package novelty

import (
	"bytes"
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/segment"
)

type scanned struct {
	frame *register.Frame
	mask  *segment.Mask
	part  *register.Part
}

// scan draws the body and marks an organ in it.
func scan(t *testing.T, b *phantom.Body, how phantom.Lying, inPlane, slice float64, organ string) scanned {
	t.Helper()
	b.Low, b.High = -150, 90
	s := b.Scan(how, inPlane, slice, 150)
	f := &register.Frame{Dims: segment.Dims{Slices: s.Slices, Rows: s.Rows, Columns: s.Columns}, Origin: s.Origin}
	for a := range 3 {
		f.Steps[0][a], f.Steps[1][a], f.Steps[2][a] = how[0][a]*inPlane, how[1][a]*inPlane, how[2][a]*slice
	}
	mask, err := segment.NewMask(f.Dims)
	if err != nil {
		t.Fatal(err)
	}
	for i := range s.Values {
		z, row, column := i/(s.Rows*s.Columns), i/s.Columns%s.Rows, i%s.Columns
		p := f.Place(float64(z), float64(row), float64(column))
		if phantom.Organs[organ].Holds(p[0], p[1], p[2]) && math.Hypot(p[0], p[1]) > 22 && !phantom.Organs[phantom.Gallbladder].Holds(p[0], p[1], p[2]) {
			mask.Add(z, segment.Run{Row: row, Start: column, End: column + 1})
		}
	}
	box, _ := mask.Bounds()
	part, err := register.LoadPart(t.Context(), s, f.Dims, f.Around(box, MarginMm))
	if err != nil {
		t.Fatal(err)
	}
	return scanned{f, mask, part}
}

func describe(t *testing.T, b *phantom.Body, organ string) *Set {
	t.Helper()
	s := scan(t, b, phantom.Supine, 2, 2.5, organ)
	set, err := Describe(t.Context(), s.frame, s.mask, s.part, false)
	if err != nil {
		t.Fatal(err)
	}
	if Bytes(s.frame, s.part.Box) < int64(len(s.part.Values)) {
		t.Error("too little memory is reckoned with")
	}
	return set
}

// lesion is a part of the liver with another density.
var lesion = phantom.Ellipsoid{Centre: [3]float64{-90, -50, 20}, Radius: [3]float64{12, 12, 12}}

func withLesion(hu float64) *phantom.Body {
	b := phantom.Plain()
	b.Extra = func(x, y, z float64) (float64, bool) { return hu, lesion.Holds(x, y, z) }
	return b
}

const minZ = 5

func found(regions []Region) bool {
	return len(regions) > 0 && register.Distance(regions[0].CentreMm, lesion.Centre) < 8
}

func TestALesionIsUnlikeTheRestOfTheLiver(t *testing.T) {
	for _, hu := range []float64{15, 110} {
		q := describe(t, withLesion(hu), phantom.Liver)
		s, err := Self(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		r := Regions(q, []Score{s}, minZ)
		if !found(r) || r[0].VolumeMl < 1 || r[0].VolumeMl > 40 || !slices.Equal(r[0].Flagged, []int{0}) {
			t.Errorf("%g HU: %+v", hu, r)
		}
		for a := range 3 {
			if r[0].Low[a] > r[0].CentreMm[a] || r[0].High[a] < r[0].CentreMm[a] {
				t.Errorf("%+v", r[0])
			}
		}
		grid := Quantised(q, s)
		at := q.Patches[r[0].Patch].At
		if len(grid) != q.Count[0]*q.Count[1]*q.Count[2] || grid[(at[2]*q.Count[1]+at[1])*q.Count[0]+at[0]] < 1+minZ*ScoreSteps || grid[0] != 0 {
			t.Error("the grid of scores does not show it")
		}
	}
}

func TestAnEvenLiverHasNothingUnusual(t *testing.T) {
	q := describe(t, phantom.Plain(), phantom.Liver)
	s, err := Self(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if r := Regions(q, []Score{s}, minZ); len(r) != 0 {
		t.Errorf("%d of %d cubes: %+v", len(r), len(q.Patches), r)
	}
}

// The scan of the second date is noisier and has contrast agent: only the
// lesion that is new stands out.
func TestALesionIsNewAgainstAnotherDate(t *testing.T) {
	before := describe(t, phantom.Plain(), phantom.Liver)
	b := withLesion(60)
	b.Density, b.Noise = phantom.Contrasted().Density, 18
	q := describe(t, b, phantom.Liver)
	move := register.Identity()
	s, err := Compare(t.Context(), q, []Reference{{Set: before, ToQuery: &move}})
	if err != nil {
		t.Fatal(err)
	}
	if r := Regions(q, []Score{s}, minZ); !found(r) {
		t.Errorf("%+v", r)
	}
	// Two comparisons that agree come first.
	self, err := Self(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if r := Regions(q, []Score{self, s}, minZ); !found(r) || len(r[0].Flagged) != 2 {
		t.Errorf("%+v", r)
	}
	// Far away there is nothing to compare with.
	move.Move = register.Vec{500}
	if s, err = Compare(t.Context(), q, []Reference{{Set: before, ToQuery: &move}}); err != nil || !math.IsNaN(s.Z[0]) {
		t.Errorf("%v %v", s.Z[0], err)
	}
	if grid := Quantised(q, s); slices.Max(grid) != 0 || len(Regions(q, []Score{s}, minZ)) != 0 {
		t.Error("scores out of nothing")
	}
}

// The fat in the hollow of a kidney is not a part of it.
func TestTheHollowOfAKidneyIsLeftOut(t *testing.T) {
	fat := phantom.Ellipsoid{Centre: [3]float64{68, -20, -72}, Radius: [3]float64{8, 8, 20}}
	b := phantom.Plain()
	b.Extra = func(x, y, z float64) (float64, bool) { return -90, fat.Holds(x, y, z) }
	s := scan(t, b, phantom.Supine, 2, 2.5, phantom.LeftKidney)
	for hollow, want := range map[bool]bool{true: false, false: true} {
		q, err := Describe(t.Context(), s.frame, s.mask, s.part, hollow)
		if err != nil {
			t.Fatal(err)
		}
		least := float32(0)
		for i := range q.Patches {
			least = min(least, q.Patches[i].Vector[0])
		}
		if got := least < -4; got != want {
			t.Errorf("hollow %v: the least dense tenth of a cube is %g below the tissue", hollow, least)
		}
	}
}

func TestTheOtherKidneyIsAMirrorImage(t *testing.T) {
	left, right := describe(t, phantom.Plain(), phantom.LeftKidney), describe(t, phantom.Plain(), phantom.RightKidney)
	i := len(left.Patches) / 3
	plain := Similar(left, i, []Reference{{Set: right}}, 1)[0]
	mirrored := Similar(left, i, []Reference{{Set: right, Mirrored: true}}, 1)[0]
	at := func(s *Set, i int) float32 { return s.Patches[i].Vector[atPlace] }
	if math.Abs(float64(at(left, i)+at(right, mirrored.Patch))) > math.Abs(float64(at(left, i)+at(right, plain.Patch)))+0.1 {
		t.Errorf("%+v %+v", plain, mirrored)
	}
	many := Similar(left, i, []Reference{{Set: right, Mirrored: true}, {Set: left}}, 5)
	if len(many) != 5 || !slices.IsSortedFunc(many, func(a, b Match) int { return int(math.Copysign(1, a.Distance-b.Distance)) }) {
		t.Errorf("%+v", many)
	}
	if many[0].Reference != 1 || many[0].Patch != i || many[0].Distance != 0 {
		t.Errorf("the most similar cube is the cube itself: %+v", many[0])
	}
}

// The vectors are those of the patient, however the scanner stored the scan,
// and with thick slices too.
func TestVectorsDoNotDependOnTheScan(t *testing.T) {
	want := describe(t, withLesion(15), phantom.Liver)
	for name, s := range map[string]scanned{
		"feet first":   scan(t, withLesion(15), phantom.FeetFirst, 2, 2.5, phantom.Liver),
		"thick slices": scan(t, withLesion(15), phantom.Supine, 2, 5, phantom.Liver),
	} {
		got, err := Describe(t.Context(), s.frame, s.mask, s.part, false)
		if err != nil {
			t.Fatal(err)
		}
		move := register.Identity()
		score, err := Compare(t.Context(), got, []Reference{{Set: want, ToQuery: &move}})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(got.Patches); math.Abs(float64(n)/float64(len(want.Patches))-1) > 0.15 {
			t.Errorf("%s: %d cubes, want about %d", name, n, len(want.Patches))
		}
		own, err := Self(t.Context(), got)
		if err != nil {
			t.Fatal(err)
		}
		if r := Regions(got, []Score{own}, minZ); !found(r) {
			t.Errorf("%s: %+v", name, r)
		}
		if score.Best[0].Distance > 3 {
			t.Errorf("%s: %+v", name, score.Best[0])
		}
	}
}

func TestASmallStructureHasNoCubes(t *testing.T) {
	s := scan(t, phantom.Plain(), phantom.Supine, 2, 2.5, phantom.LeftKidney)
	tiny, err := segment.NewMask(s.frame.Dims)
	if err != nil {
		t.Fatal(err)
	}
	box, _ := s.mask.Bounds()
	tiny.Add(box.Slices.Start+5, segment.Run{Row: box.Rows.Start + 5, Start: box.Columns.Start + 5, End: box.Columns.Start + 6})
	set, err := Describe(t.Context(), s.frame, tiny, s.part, false)
	if err != nil || len(set.Patches) != 0 {
		t.Fatalf("%+v %v", set, err)
	}
	if score, err := Self(t.Context(), set); err != nil || len(score.Z) != 0 {
		t.Errorf("%+v %v", score, err)
	}
	if quantile(nil, 0.5) != 0 {
		t.Error("a quantile of nothing")
	}
}

func TestDescribeAndCompareStop(t *testing.T) {
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	s := scan(t, phantom.Plain(), phantom.Supine, 3, 5, phantom.Spleen)
	if _, err := Describe(stopped, s.frame, s.mask, s.part, false); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	q, err := Describe(t.Context(), s.frame, s.mask, s.part, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Self(stopped, q); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	for calls := range 40 {
		if _, err := Describe(&countdown{Context: t.Context(), left: calls}, s.frame, s.mask, s.part, false); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("%v", err)
		}
	}
}

// countdown ends after some calls of Err.
type countdown struct {
	context.Context

	left int
}

func (c *countdown) Err() error {
	if c.left--; c.left < 0 {
		return context.Canceled
	}
	return nil
}

func TestEncoding(t *testing.T) {
	want := &Set{Origin: register.Vec{1, -2.5, 3}, Count: [3]int{4, 5, 6}, Patches: []Patch{{At: [3]int{1, 2, 3}, Vector: make([]float32, Dims)}, {At: [3]int{3, 4, 5}, Vector: make([]float32, Dims)}}}
	want.Patches[1].Vector[7] = -1.25
	data := want.Encode()
	got, err := Decode(data)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	change := func(at int, value byte) []byte {
		b := bytes.Clone(data)
		b[at] = value
		return b
	}
	first := len(data) - 2*patchBytes
	for name, bad := range map[string][]byte{
		"nothing": nil, "cut": data[:len(data)-1], "other": change(0, 'X'), "a later version": change(4, 9),
		"a place outside": change(first, 200), "no number": change(first+6+3, 0x7f)[:len(data)],
	} {
		if name == "no number" {
			bad[first+6+2] = 0xc0
		}
		if _, err := Decode(bad); !errors.Is(err, ErrEncoding) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

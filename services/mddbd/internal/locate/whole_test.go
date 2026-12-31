package locate

import (
	"context"
	"errors"
	"math"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/segment"
)

// whole scans phantom.Whole with the end of the lumbar spine known.
func whole(b *phantom.Body, how phantom.Lying, inPlane, slice float64) Series {
	drawn := b.Scan(how, inPlane, slice, phantom.Half)
	s := Series{
		Dims:         segment.Dims{Slices: drawn.Slices, Rows: drawn.Rows, Columns: drawn.Columns},
		Spacing:      segment.Spacing{Slice: slice, Row: inPlane, Column: inPlane},
		RowDirection: how[0], ColumnDirection: how[1], SliceDirection: how[2], Reader: drawn,
	}
	s.Sacrum = &Endplate{Centre: voxelAt(drawn, [3]float64{0, 0, phantom.LumbarEnd}), Normal: [3]float64{0, 0, 1}}
	return s
}

// voxelAt is the place of the body in voxels.
func voxelAt(s *phantom.Scan, at [3]float64) segment.Point {
	var index [3]float64
	for axis, size := range [3]float64{s.InPlane, s.InPlane, s.Slice} {
		for a := range at {
			index[axis] += (at[a] - s.Origin[a]) * s.How[axis][a] / size
		}
	}
	return segment.Point{Slice: index[2], Row: index[1], Column: index[0]}
}

// wholeVolumes are those of the drawn organs that are no ellipsoids, in ml.
var wholeVolumes = map[Organ]float64{
	LeftHipBone: 180, RightHipBone: 180, Sacrum: 184, LeftRibs: 167, RightRibs: 167, LeftLung: 1605, RightLung: 1590,
	LeftPsoas: 118, RightPsoas: 118,
}

func TestFindEverythingInAWholeScan(t *testing.T) {
	for name, how := range map[string]phantom.Lying{"on the front": phantom.Prone} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := phantom.Whole()
			s := whole(body, how, 2.5, 2.5)
			finder, err := NewFinder(t.Context(), s)
			if err != nil {
				t.Fatal(err)
			}
			for _, organ := range Organs() {
				f, err := finder.Find(t.Context(), organ)
				if err != nil {
					t.Errorf("%s: %v", organ, err)
					if refusal := (*Refusal)(nil); errors.As(err, &refusal) {
						t.Log(refusal.Confidence, refusal.Checks)
					}
					continue
				}
				ml, mean := extract(t, s, organ, f)
				if want, known := wholeVolumes[organ]; known && math.Abs(ml/want-1) > 0.15 {
					t.Errorf("%s: %.0f ml, drawn about %.0f", organ, ml, want)
				}
				shape, known := phantom.More[string(organ)]
				if want := shape.VolumeMl(); known && math.Abs(ml/want-1) > 0.15 {
					t.Errorf("%s: %.0f ml, drawn %.0f", organ, ml, want)
				}
				if want := body.Density[string(organ)]; known && organ != Stomach && math.Abs(mean-want) > 20 {
					t.Errorf("%s: mean of %.0f HU, drawn %.0f", organ, mean, want)
				}
			}
		})
	}
}

// over draws something over a body.
func over(b *phantom.Body, draw func(x, y, z float64) (float64, bool)) {
	inner := b.Extra
	b.Extra = func(x, y, z float64) (float64, bool) {
		if hu, ok := draw(x, y, z); ok {
			return hu, true
		}
		return inner(x, y, z)
	}
}

// A stomach with fluid above food, and a dense mass beside the ribs.
func TestMixedContentAndThickBone(t *testing.T) {
	b := phantom.Whole()
	stomach := phantom.Ellipsoid{Centre: [3]float64{55, -106, 20}, Radius: [3]float64{38, 26, 58}}
	mass := phantom.Ellipsoid{Centre: [3]float64{-110, -20, -120}, Radius: [3]float64{18, 18, 18}}
	over(b, func(x, y, z float64) (float64, bool) {
		if mass.Holds(x, y, z) {
			return 700, true
		}
		if z > 20 {
			return 5, stomach.Holds(x, y, z)
		}
		return 65, stomach.Holds(x, y, z)
	})
	s := whole(b, phantom.Supine, 2.5, 2.5)
	finder, err := NewFinder(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	for organ, want := range map[Organ]float64{Stomach: stomach.VolumeMl(), RightRibs: wholeVolumes[RightRibs]} {
		f, err := finder.Find(t.Context(), organ)
		if err != nil {
			t.Errorf("%s: %v", organ, err)
			continue
		}
		if ml, _ := extract(t, s, organ, f); math.Abs(ml/want-1) > 0.15 {
			t.Errorf("%s: %.0f ml, drawn %.0f", organ, ml, want)
		}
	}
	if _, inside := finder.grid.cellOf([3]float64{-50, 0, 0}); inside || finder.inBody([3]float64{-50, 0, 0}) {
		t.Error("a place beside the scan")
	}
	broken := errors.New("broken")
	r := &filledReader{SliceReader: failing{s.Reader, 0, broken}}
	if err := r.ReadSlice(t.Context(), 0, nil); !errors.Is(err, broken) {
		t.Error(err)
	}
}

func TestWholeScanRefuses(t *testing.T) {
	changed := func(change func(*phantom.Body)) *phantom.Body {
		b := phantom.Whole()
		change(b)
		return b
	}
	for name, c := range map[string]struct {
		body *phantom.Body
		want map[Organ]string
	}{
		"no hips in the scan": {changed(func(b *phantom.Body) { b.Low = -240 }), map[Organ]string{
			UrinaryBladder: ReasonOutsideRange, LeftHipBone: ReasonOutsideRange, Sacrum: ReasonOutsideRange, RightFemoralHead: ReasonOutsideRange,
		}},
		"no stomach": {changed(func(b *phantom.Body) { b.Missing[phantom.Stomach] = true }), map[Organ]string{
			Stomach: ReasonNotFound, Pancreas: ReasonNotFound,
		}},
		"an empty bladder": {changed(func(b *phantom.Body) { b.Missing[phantom.UrinaryBladder] = true }), map[Organ]string{UrinaryBladder: ReasonNotFound}},
		"a pelvis": {changed(func(b *phantom.Body) { b.High = -172 }), map[Organ]string{
			Liver: ReasonNotAbdomen, LeftLung: ReasonOutsideRange, LeftRibs: ReasonOutsideRange, UrinaryBladder: "", RightFemoralHead: "",
		}},
		"no ribs": {changed(func(b *phantom.Body) {
			over(b, func(x, y, z float64) (float64, bool) {
				return -100, z > -100 && math.Hypot(x/150, (y+45)/100) > 0.96 && math.Hypot(x/165, (y+45)/115) < 1
			})
		}), map[Organ]string{RightRibs: ReasonNotFound}},
		"half of a hip bone": {changed(func(b *phantom.Body) {
			over(b, func(x, _, z float64) (float64, bool) { return -100, x > 40 && x < 145 && z > -255 && z < -185 })
		}), map[Organ]string{LeftHipBone: ReasonAmbiguous}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			finder, err := NewFinder(t.Context(), whole(c.body, phantom.Supine, 3, 3))
			if err != nil {
				t.Fatal(err)
			}
			for organ, want := range c.want {
				_, err := finder.Find(t.Context(), organ)
				refusal := &Refusal{}
				if err != nil && !errors.As(err, &refusal) {
					t.Fatal(err)
				}
				if refusal.Reason != want {
					t.Errorf("%s: %q, want %q: %+v", organ, refusal.Reason, want, refusal)
				}
			}
		})
	}
}

func TestPartsOfAWholeScan(t *testing.T) {
	body := phantom.Whole()
	s := whole(body, phantom.FeetFirst, 2.5, 2.5)
	s.Sacrum = nil
	finder, err := NewFinder(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := finder.Find(t.Context(), "heart"); !errors.Is(err, ErrOrgan) {
		t.Error(err)
	}
	for _, organ := range []Organ{Sacrum, LeftHipBone} {
		_, err := finder.Find(t.Context(), organ)
		if refusal := (*Refusal)(nil); (organ == Sacrum) != (errors.As(err, &refusal) && refusal.Reason == ReasonNoSpine) {
			t.Errorf("%s: %v", organ, err)
		}
	}
	heads, err := finder.FemoralHeads(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for side, name := range []string{phantom.LeftFemoralHead, phantom.RightFemoralHead} {
		drawn := voxelAt(s.Reader.(*phantom.Scan), phantom.More[name].Centre)
		c := heads[side].Centre
		if off := 2.5 * math.Hypot(math.Hypot(c.Slice-drawn.Slice, c.Row-drawn.Row), c.Column-drawn.Column); off > 1.5 || math.Abs(heads[side].RadiusMm-phantom.HeadRadius) > 1 {
			t.Errorf("%s: %+v, drawn at %+v", name, heads[side], drawn)
		}
	}
	if _, err := (&Finder{soughtHips: true}).FemoralHeads(t.Context()); err == nil {
		t.Error("heads without hips")
	}
}

// Ribs of a scan of the whole trunk, of which only the lower ones are searched.
func TestRibsOfATallScan(t *testing.T) {
	b := phantom.Whole()
	b.Low, b.High = -190, 160
	f, err := Find(t.Context(), whole(b, phantom.Supine, 5, 5), LeftRibs)
	if err != nil {
		t.Fatal(err)
	}
	if last := f.Checks[len(f.Checks)-1]; !f.CutOff || last.Statement == "" || last.Passed {
		t.Errorf("%+v", f)
	}
}

// The context ends, or a slice cannot be read, at each step in turn.
func TestWholeScanPassesOnErrors(t *testing.T) {
	broken := errors.New("broken")
	for _, organ := range []Organ{LeftRibs, Pancreas, UrinaryBladder, Sacrum, LeftFemoralHead} {
		t.Run(string(organ), func(t *testing.T) {
			t.Parallel()
			s := whole(phantom.Whole(), phantom.Supine, 5, 5)
			intact := s.Reader
			finder, err := NewFinder(t.Context(), s)
			if err != nil {
				t.Fatal(err)
			}
			finder.series.Reader = failing{intact, 20, broken}
			if organ == LeftRibs {
				finder.series.Reader = failing{intact, 60, broken}
			}
			if _, err := finder.Find(t.Context(), organ); organ != Pancreas && !errors.Is(err, broken) {
				t.Error(err)
			}
			finder.series.Reader = intact
			for looks := 0; looks < 2000; looks += 1 + looks {
				fresh := &Finder{series: finder.series, grid: finder.grid, raw: finder.raw, marks: finder.marks, regions: map[Organ]*region{}, parts: map[Organ]*part{}}
				if _, err := fresh.Find(&countdown{Context: t.Context(), left: looks}, organ); err == nil {
					return
				} else if refusal := (*Refusal)(nil); !errors.Is(err, context.Canceled) && !errors.As(err, &refusal) {
					t.Fatal(err)
				}
			}
		})
	}
}

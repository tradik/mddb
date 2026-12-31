package vessels

import (
	"context"
	"sync"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

// drawing is a phantom with its series, masks and result.
type drawing struct {
	series Series
	organs Organs
	*Vessels
}

func analysed(p *phantom, directions [3]Vec, mm float64) *drawing {
	d := &drawing{series: p.scan(directions, cubes(mm))}
	d.organs = organs(d.series)
	var err error
	if d.Vessels, err = Analyse(context.Background(), Input{Series: d.series, Organs: d.organs}, Options{}); err != nil {
		panic(err)
	}
	return d
}

// The results that more than one test looks at. Every one takes some seconds.
var (
	arterialResult = sync.OnceValue(func() *drawing { return analysed(arterial(), supine, 1.2) })
	venousResult   = sync.OnceValue(func() *drawing { return analysed(venous(), supine, 1.2) })
	alteredResult  = sync.OnceValue(func() *drawing { return analysed(altered(), supine, 0.8) })
	nativeResult   = sync.OnceValue(func() *drawing { return analysed(calcified(), prone, 1.2) })
)

// calcified is a trunk without contrast agent, with calcium at the origin of the
// superior mesenteric artery, in the right iliac artery and in a muscle.
func calcified() *phantom {
	p := native()
	p.extra = func(at Vec) (float64, bool) {
		if distance(at, Vec{8, -26, 131}) < 2 || distance(at, Vec{52, 28, 60}) < 2 || distance(at, Vec{-9, -15, 26}) < 2.2 {
			return 700, true
		}
		return 0, false
	}
	return p
}

func (d *drawing) system(name string) *System {
	for i := range d.Systems {
		if d.Systems[i].System == name {
			return &d.Systems[i]
		}
	}
	return nil
}

func (d *drawing) vessel(t *testing.T, name string) *Vessel {
	t.Helper()
	for _, s := range d.Systems {
		for i := range s.Vessels {
			if s.Vessels[i].Name == name {
				return &s.Vessels[i]
			}
		}
	}
	t.Fatalf("%s was not found", name)
	return nil
}

// marked are the places of a kind.
func (d *drawing) marked(kind string) (out []Review) {
	for _, r := range d.PlacesToReview {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

func (d *drawing) nothingMarked(t *testing.T) {
	t.Helper()
	for _, r := range d.PlacesToReview {
		t.Errorf("%s of %s at %v is marked: %v", r.Kind, r.Name, r.Centre.Mm, r.Reasons)
	}
}

// contains checks that the error of a value takes in what was drawn, and that the
// value is not far from it.
func contains(t *testing.T, what string, v Value, drawn, within float64) {
	t.Helper()
	if v.Uncertainty.Low > drawn || v.Uncertainty.High < drawn || v.Value < drawn-within || v.Value > drawn+within {
		t.Errorf("%s is %v [%v, %v], drawn %v", what, v.Value, v.Uncertainty.Low, v.Uncertainty.High, drawn)
	}
}

func value(v, plusMinus float64) Value { return measured.New(v, 1, measured.Even("test", plusMinus)) }

// arterialAt measures the aorta of a series.
func arterialAt(t *testing.T, s Series) *aorta.Aorta {
	t.Helper()
	a, err := aorta.Analyse(t.Context(), s, aorta.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// overlaps reports whether a mask holds the inside of a drawn organ.
func overlaps(s Series, m *segment.Mask, organ [2]Vec) bool {
	inside := mask(s, [2]Vec{organ[0], {organ[1][0] - 7, organ[1][1] - 7, organ[1][2] - 7}})
	for slice := range s.Dims.Slices {
		for row := range s.Dims.Rows {
			for column := range s.Dims.Columns {
				if inside.At(slice, row, column) && m.At(slice, row, column) {
					return true
				}
			}
		}
	}
	return false
}

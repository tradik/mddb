package aorta

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"mddb/internal/segment"
)

func small() Series {
	s := drawn(func(vec) float64 { return 40 }, 0, vec{0, 0, 0}, vec{60, 60, 60}, supine, segment.Spacing{Slice: 2, Row: 2, Column: 2})
	return s
}

func TestRefusedBeforeReading(t *testing.T) {
	for reason, change := range map[string]func(s *Series){
		ReasonNotCT:       func(s *Series) { s.Modality = "MR" },
		ReasonGeometry:    func(s *Series) { s.Dims.Slices = 3 },
		ReasonThickSlices: func(s *Series) { s.SliceThicknessMm = 6 },
	} {
		s := small()
		change(&s)
		refused(t, s, Options{}, reason)
	}
	s := small()
	s.RowDirection = s.ColumnDirection
	refused(t, s, Options{}, ReasonGeometry)
}

func TestRefusedScans(t *testing.T) {
	refused(t, small(), Options{}, ReasonNotInView)
	for name, base := range map[string]func() *phantom{"native": native, "enhanced": enhanced} {
		p := base()
		p.absent = true
		t.Run("no aorta, "+name, func(t *testing.T) { refused(t, p.usual(), Options{}, ReasonNotInView) })
	}
	p := enhanced()
	p.metal, p.layerLow, p.layerHigh = true, 60, 205
	refused(t, p.usual(), Options{}, ReasonMetal)
	refused(t, native().usual(), Options{MaxBytes: 1 << 20}, ReasonTooLarge)
}

func TestMetalInAPart(t *testing.T) {
	p := enhanced()
	p.metal, p.layerLow, p.layerHigh = true, 100, 120
	a := analysed(t, p.usual(), Options{})
	metal := 0
	for _, s := range a.Stations {
		if s.Metal {
			metal++
		}
	}
	if metal < 3 || metal > 8 {
		t.Errorf("metal at %d stations", metal)
	}
	if len(a.Warnings) < 2 {
		t.Errorf("no warning about metal in %q", a.Warnings)
	}
}

func TestOptions(t *testing.T) {
	for _, o := range []Options{{MaxAbdominalMm: -1}, {MaxWideningRatio: 11}, {MinCalciumShare: 2}, {MaxSliceMm: 6}, {MaxBytes: -1}} {
		if _, err := Analyse(t.Context(), small(), o); !errors.Is(err, ErrOptions) {
			t.Errorf("%+v gives %v", o, err)
		}
	}
	o, err := Options{MaxIliacMm: 20}.resolve()
	if err != nil || o.MaxIliacMm != 20 || o.MaxAbdominalMm != DefaultMaxAbdominalMm || o.MaxBytes != DefaultMaxBytes {
		t.Errorf("resolved to %+v, %v", o, err)
	}
}

func TestBytes(t *testing.T) {
	s := native().usual()
	s.Dims, s.Spacing = segment.Dims{Slices: 600, Rows: 512, Columns: 512}, segment.Spacing{Slice: 0.8, Row: 0.8, Column: 0.8}
	got := Bytes(s)
	if got < 300<<20 || got > 700<<20 {
		t.Errorf("a usual scan needs %d MiB", got>>20)
	}
	if Bytes(Series{}) != workBytes {
		t.Error("a series that is no volume needs memory")
	}
}

func TestReadError(t *testing.T) {
	s := native().usual()
	m := s.Reader.(*memory)
	for _, after := range []int{0, s.Dims.Slices} { // in the survey and around the vessel
		m.reads, m.failAt, m.after = 0, 50, after
		if _, err := Analyse(t.Context(), s, Options{}); !errors.Is(err, errRead) {
			t.Errorf("after %d reads: %v", after, err)
		}
	}
}

// probe is a context that ends after a number of looks at it.
type probe struct {
	context.Context
	left atomic.Int64
}

func (p *probe) Err() error {
	if p.left.Add(-1) < 0 {
		return context.Canceled
	}
	return nil
}

func TestCancelled(t *testing.T) {
	s := native().usual()
	all := &probe{Context: t.Context()}
	const many = 1 << 40
	all.left.Store(many)
	a, err := Analyse(all, s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	looks := many - all.left.Load()
	sections := int64(2*len(a.Stations) - 1)
	// Reading a slice takes two looks, and then the vessel is searched for. The
	// last looks are those while the voxels are counted, one for each
	// cross-section, and before them those for the details, for the two arteries
	// below and for the bifurcation.
	for _, after := range []int64{0, int64(2*s.Dims.Slices) + 10, looks / 2, looks - 2*sections - 110, looks - 2*sections - 8, looks - sections - 3, looks - 2} {
		p := &probe{Context: t.Context()}
		p.left.Store(after)
		if _, err := Analyse(p, s, Options{}); !errors.Is(err, context.Canceled) {
			t.Errorf("after %d of %d looks: %v", after, looks, err)
		}
	}
}

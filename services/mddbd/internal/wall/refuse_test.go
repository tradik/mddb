package wall

import (
	"errors"
	"math"
	"testing"

	"mddb/internal/bodycomp/trunk"

	"mddb/internal/segment"
)

// even is a series in which every voxel has the same value.
func even(value int16) Series {
	p := plain()
	s := p.scan(supine, segment.Spacing{Slice: 4, Row: 4, Column: 4}, wide)
	m := s.Reader.(*memory)
	for i := range m.values {
		m.values[i] = value
	}
	return s
}

func TestRefusals(t *testing.T) {
	coarse := segment.Spacing{Slice: 4, Row: 3, Column: 3}
	body := plain().scan(supine, coarse, wide)
	short := plain()
	short.high = 140
	onlyFat := plain().scan(supine, coarse, wide)
	for i, v := range onlyFat.Reader.(*memory).values {
		if v > -150 {
			onlyFat.Reader.(*memory).values[i] = -100
		}
	}
	g, err := trunk.NewGeometry(body)
	if err != nil {
		t.Fatal(err)
	}
	withoutSheet := planeBytes(g, body)
	for name, c := range map[string]struct {
		s      Series
		o      Options
		reason string
	}{
		"another modality": {func() Series { s := body; s.Modality = "MR"; return s }(), Options{}, ReasonNotCT},
		"no volume":        {func() Series { s := body; s.Spacing.Row = 0; return s }(), Options{}, ReasonGeometry},
		"distant slices":   {func() Series { s := body; s.Spacing.Slice = 7; return s }(), Options{}, ReasonThickSlices},
		"thick slices":     {func() Series { s := body; s.SliceThicknessMm = 8; return s }(), Options{}, ReasonThickSlices},
		"memory":           {body, Options{MaxBytes: 1 << 20}, ReasonTooLarge},
		"memory of sheet":  {body, Options{MaxBytes: withoutSheet}, ReasonTooLarge},
		"air":              {even(-1000), Options{}, ReasonNoBody},
		"no muscle":        {onlyFat, Options{}, ReasonNoLayer},
		"short":            {short.scan(supine, coarse, wide), Options{}, ReasonNoBody},
	} {
		t.Run(name, func(t *testing.T) {
			w, err := Analyse(t.Context(), c.s, c.o)
			var refusal *Refusal
			if w != nil || !errors.As(err, &refusal) || refusal.Reason != c.reason {
				t.Errorf("got %v, %v", w != nil, err)
			}
		})
	}
	if Bytes(Series{}) != 0 || Bytes(body) <= 0 {
		t.Error("the memory is not told")
	}
}

func TestOptions(t *testing.T) {
	o, err := Options{MinOpeningMm: 12}.resolve()
	if err != nil || o.MinOpeningMm != 12 || o.MinProtrusionMl != DefaultMinProtrusionMl || o.MaxBytes != DefaultMaxBytes {
		t.Errorf("got %+v, %v", o, err)
	}
	for _, o := range []Options{{MinOpeningMm: -1}, {MinProtrusionMl: math.NaN()}, {MaxSliceMm: 11}, {MaxBytes: -1}} {
		if _, err := Analyse(t.Context(), Series{}, o); !errors.Is(err, ErrOptions) {
			t.Errorf("%+v gives %v", o, err)
		}
	}
}

func TestLimitsDecideWhatIsSuggested(t *testing.T) {
	p := with(fatHernia())
	w, err := Analyse(t.Context(), p.scan(supine, usual, wide), Options{MinOpeningMm: 60})
	if err != nil || len(w.PlacesToReview) != 0 || w.Options.MinOpeningMm != 60 {
		t.Errorf("%v, suggested %+v", err, w.PlacesToReview)
	}
}

func TestUnreadableSlice(t *testing.T) {
	s := plain().scan(supine, segment.Spacing{Slice: 4, Row: 3, Column: 3}, wide)
	s.Reader.(*memory).failAt = 10
	if _, err := Analyse(t.Context(), s, Options{}); !errors.Is(err, errRead) {
		t.Errorf("got %v", err)
	}
}

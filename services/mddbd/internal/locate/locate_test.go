package locate

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/segment"
)

func TestFindEveryOrganHoweverThePatientLies(t *testing.T) {
	for name, c := range map[string]struct {
		body           *phantom.Body
		how            phantom.Lying
		inPlane, slice float64
	}{
		"on the back":           {phantom.Plain(), phantom.Supine, 2.5, 5},
		"on the front":          {phantom.Plain(), phantom.Prone, 2.5, 4},
		"on the side":           {phantom.Contrasted(), phantom.OnTheSide, 2.5, 5},
		"feet first, contrast":  {phantom.Contrasted(), phantom.FeetFirst, 2.5, 3},
		"thin slices, contrast": {phantom.Contrasted(), phantom.Prone, 1.25, 2.5},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := scan(c.body, c.how, c.inPlane, c.slice)
			for _, organ := range Organs() {
				f, err := Find(t.Context(), s, organ)
				if err != nil {
					t.Errorf("%s: %v", organ, err)
					var refusal *Refusal
					if errors.As(err, &refusal) {
						t.Log(refusal.Confidence, refusal.Checks)
					}
					continue
				}
				ml, mean := extract(t, s, organ, f)
				if want := phantom.Organs[string(organ)].VolumeMl(); math.Abs(ml/want-1) > 0.12 {
					t.Errorf("%s: %.0f ml, drawn %.0f", organ, ml, want)
				}
				if want := c.body.Density[string(organ)]; math.Abs(mean-want) > 12 {
					t.Errorf("%s: mean of %.0f HU, drawn %.0f", organ, mean, want)
				}
				if f.CutOff || f.Confidence < leastConfidence || len(f.Checks) < len(checkNames)+1 {
					t.Errorf("%s: %+v", organ, f)
				}
			}
		})
	}
}

// reasonOf is the reason of a refusal, "" for a result.
func reasonOf(t *testing.T, s Series, organ Organ) (string, *Refusal) {
	t.Helper()
	_, err := Find(t.Context(), s, organ)
	if err == nil {
		return "", nil
	}
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Error() == "" {
		t.Fatalf("%v", err)
	}
	return refusal.Reason, refusal
}

func TestFindRefuses(t *testing.T) {
	without := func(organ Organ) *phantom.Body {
		b := phantom.Plain()
		b.Missing = map[string]bool{string(organ): true}
		return b
	}
	changed := func(change func(*phantom.Body)) *phantom.Body {
		b := phantom.Plain()
		change(b)
		return b
	}
	for name, c := range map[string]struct {
		body  *phantom.Body
		organ Organ
		want  []string
	}{
		"no kidney there":     {without(LeftKidney), LeftKidney, []string{ReasonNotFound, ReasonAmbiguous}},
		"no spleen there":     {without(Spleen), Spleen, []string{ReasonNotFound, ReasonAmbiguous}},
		"no gallbladder":      {without(Gallbladder), Gallbladder, []string{ReasonNotFound}},
		"no liver to look at": {without(Liver), Gallbladder, []string{ReasonNotFound, ReasonAmbiguous}},
		"a liver like fluid":  {changed(func(b *phantom.Body) { b.Density[phantom.Liver] = 18 }), Gallbladder, []string{ReasonNotFound, ReasonAmbiguous}},
		"legs or an arm":      {changed(func(b *phantom.Body) { b.Spine = false }), Liver, []string{ReasonNotAbdomen}},
		"a chest":             {changed(func(b *phantom.Body) { b.Low, b.High = 100, 300 }), LeftKidney, []string{ReasonNotAbdomen, ReasonOutsideRange, ReasonNotFound}},
		"a pelvis":            {changed(func(b *phantom.Body) { b.Low, b.High = -400, -172 }), Liver, []string{ReasonNotAbdomen}},
		"starts below liver":  {changed(func(b *phantom.Body) { b.Low, b.High = -300, -25 }), Liver, []string{ReasonOutsideRange}},
		"two kidneys on one side": {changed(func(b *phantom.Body) {
			b.Density[phantom.LeftKidney] = 32
			b.Extra = func(x, y, z float64) (float64, bool) {
				e := phantom.Ellipsoid{Centre: [3]float64{85, -76, -72}, Radius: [3]float64{28, 25, 55}}
				return 32, e.Holds(x, y, z)
			}
		}), LeftKidney, []string{ReasonAmbiguous}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reason, refusal := reasonOf(t, scan(c.body, phantom.Supine, 2.5, 5), c.organ)
			if !slices.Contains(c.want, reason) {
				t.Errorf("%q, want one of %q: %+v", reason, c.want, refusal)
			}
		})
	}
}

func TestFindMarksAnOrganTheScanCuts(t *testing.T) {
	b := phantom.Plain()
	b.High = 40
	s := scan(b, phantom.Supine, 2.5, 5)
	f, err := Find(t.Context(), s, Liver)
	if err != nil {
		t.Fatal(err)
	}
	if last := f.Checks[len(f.Checks)-1]; !f.CutOff || last.Name != completeCheck || last.Passed || f.Confidence > cutConfidence {
		t.Errorf("%+v", f)
	}
}

func TestFindRefusesAGeometry(t *testing.T) {
	good := Series{
		Dims: segment.Dims{Slices: 40, Rows: 64, Columns: 64}, Spacing: segment.Spacing{Slice: 5, Row: 5, Column: 5},
		RowDirection: phantom.Supine[0], ColumnDirection: phantom.Supine[1], SliceDirection: phantom.Supine[2],
	}
	coronal := good
	coronal.ColumnDirection, coronal.SliceDirection = [3]float64{0, 0.7, 0.7}, [3]float64{0, 0.7, -0.7}
	flat := good
	flat.Spacing.Slice = 0
	few := good
	few.Dims.Slices = 3
	for name, s := range map[string]Series{"coronal": coronal, "no spacing": flat, "few slices": few} {
		if reason, _ := reasonOf(t, s, Liver); reason != ReasonGeometry {
			t.Errorf("%s: %q", name, reason)
		}
	}
}

func TestFindPassesOnErrors(t *testing.T) {
	if _, err := Find(t.Context(), Series{}, "heart"); !errors.Is(err, ErrOrgan) {
		t.Error(err)
	}
	s := scan(phantom.Plain(), phantom.Supine, 5, 5)
	intact, broken := s.Reader, errors.New("broken")
	s.Reader = failing{intact, 3, broken}
	if _, err := Find(t.Context(), s, Liver); !errors.Is(err, broken) {
		t.Error(err)
	}
	s.Reader = failing{intact, -1, nil}
	// The context ends at each look at it in turn.
	for looks := range 400 {
		ctx := &countdown{Context: t.Context(), left: looks}
		if _, err := Find(ctx, s, Liver); err == nil {
			if looks < 100 {
				t.Errorf("only %d looks at the context", looks)
			}
			return
		} else if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

// failing gives an error for one slice.
type failing struct {
	segment.SliceReader
	slice int
	err   error
}

func (f failing) ReadSlice(_ context.Context, index int, dst []int16) error {
	if index == f.slice {
		return f.err
	}
	return f.SliceReader.ReadSlice(context.Background(), index, dst)
}

// countdown is a context that is cancelled after some looks at it.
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

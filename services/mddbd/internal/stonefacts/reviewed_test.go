package stonefacts

import (
	"fmt"
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/segment"
)

// reviewed finds the stone of a scan as a review does.
func reviewed(t *testing.T, in Input) (*review.Structure, *review.DenseFocus) {
	t.Helper()
	g, err := trunk.NewGeometry(in.Series)
	if err != nil {
		t.Fatal(err)
	}
	frame, box, _ := kidneyBox(g, in.Kidney)
	part, err := register.LoadPart(t.Context(), in.Series.Reader, in.Series.Dims, box)
	if err != nil {
		t.Fatal(err)
	}
	s, err := review.New(t.Context(), review.Kidney, frame, in.Kidney, part)
	if err != nil {
		t.Fatal(err)
	}
	if s.Errors, err = segment.Assess(t.Context(), in.Kidney, in.Series.Reader, in.Series.Spacing, nil); err != nil {
		t.Fatal(err)
	}
	foci, err := s.DenseFoci(t.Context(), 130, 1)
	if err != nil || len(foci.List) == 0 {
		t.Fatal(foci, err)
	}
	return s, &foci.List[0]
}

// The size and the error of the review are those of the stone, and hold the truth.
func TestSizeOfTheReview(t *testing.T) {
	for i, c := range []struct{ radius, hu, slice, noise float64 }{{2, 700, 3, 0}, {3, 1200, 3, 15}, {4, 500, 5, 10}, {5, 900, 1.5, 15}, {7, 1400, 5, 0}, {9, 600, 3, 20}} {
		b := adult(ball{Centre: Vec{80.3 + 0.2*float64(i), 24.6, 0.4 * float64(i)}, Radius: round(c.radius)})
		b.StoneHu, b.Noise = c.hu, c.noise
		how := scanner(bodyphantom.Supine, segment.Spacing{Slice: c.slice, Row: 0.8, Column: 0.8}, b)
		how.From, how.To, how.Parts = Vec{45, -10, -42}, Vec{120, 60, 42}, 3
		in := inputOf(b, how)
		s, focus := reviewed(t, in)
		var err error
		if in.Focus, err = s.Mask(focus); err != nil {
			t.Fatal(err)
		}
		// Measured apart, the diameter is the same: one function finds it.
		apart, d := analysed(t, in, Options{}).Size, focus.Errors.MaxDiameterMm.PlusMinus
		if apart.LargestDiameterMm.Value != focus.MaxDiameterMm {
			t.Errorf("the diameter is %v and %v", apart.LargestDiameterMm.Value, focus.MaxDiameterMm)
		}
		in.Reviewed = &Reviewed{VolumeMm3: focus.VolumeMm3, VolumeError: focus.Errors.VolumeMm3, LargestDiameterMm: focus.MaxDiameterMm, DiameterError: focus.Errors.MaxDiameterMm}
		size := analysed(t, in, Options{}).Size
		long, v, by := size.LargestDiameterMm, size.VolumeMm3, focus.Errors.VolumeMm3.PlusMinus
		contains(t, fmt.Sprintf("diameter of a stone of radius %g in slices of %g mm", c.radius, c.slice), &long, 2*c.radius)
		if long.Value != focus.MaxDiameterMm || math.Abs(long.Uncertainty.High-long.Value-d) > 1e-9 || math.Abs(long.Uncertainty.Low-max(0, long.Value-d)) > 1e-9 {
			t.Errorf("the review has %v +/- %v, the stone %+v", focus.MaxDiameterMm, d, long)
		}
		contains(t, fmt.Sprintf("volume of a stone of radius %g in slices of %g mm", c.radius, c.slice), &v, 4*math.Pi/3*c.radius*c.radius*c.radius)
		if v.Value != focus.VolumeMm3 || math.Abs(v.Uncertainty.High-v.Value-by) > 1e-9 || math.Abs(v.Uncertainty.Low-max(0, v.Value-by)) > 1e-9 || len(v.Uncertainty.Sources) != len(focus.Errors.VolumeMm3.Basis) {
			t.Errorf("the review has %v +/- %v, the stone %+v", focus.VolumeMm3, by, v)
		}
	}
}

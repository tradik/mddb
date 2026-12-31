package aorta

import (
	"math"
	"testing"

	"mddb/internal/segment"
)

// whole reads all of a series.
func whole(t *testing.T, s Series) *field {
	t.Helper()
	a, err := newAffine(s)
	if err != nil {
		t.Fatal(err)
	}
	all := segment.Box{Slices: segment.Range{End: s.Dims.Slices}, Rows: segment.Range{End: s.Dims.Rows}, Columns: segment.Range{End: s.Dims.Columns}}
	f, err := readField(t.Context(), s, a, all)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// tubeWith is a straight vessel in fat whose wall fades over blur mm.
func tubeWith(t *testing.T, blur, noise float64, spacing segment.Spacing) (*vessel, *field) {
	t.Helper()
	s := drawn(func(at vec) float64 {
		out := clamped((math.Hypot(at[0], at[1])-11)/blur+0.5, 0, 1)
		return 42 + out*(fatValue-42)
	}, noise, vec{-40, -40, 0}, vec{40, 40, 60}, supine, spacing)
	f := whole(t, s)
	v, err := f.refine(t.Context(), resampled([]node{{vec{0, 0, 50}, 11, true}, {vec{0, 0, 10}, 11, true}}), 42)
	if err != nil {
		t.Fatal(err)
	}
	return v, f
}

func TestErrorsGrowWithTheirCauses(t *testing.T) {
	fine := segment.Spacing{Slice: 1.5, Row: 1, Column: 1}
	measured := func(blur, noise float64, spacing segment.Spacing) (diameterErrors, float64) {
		v, f := tubeWith(t, blur, noise, spacing)
		i := len(v.sections) / 2
		return v.errorsOf(f, i), v.sections[i].shape.equivalent()
	}
	sharp, size := measured(1, 5, fine)
	covers(t, "sharp vessel", size, sharp.diameter(), 22)
	faded, size := measured(9, 5, fine)
	covers(t, "faded vessel", size, faded.diameter(), 22)
	if faded.sharp < 2*sharp.sharp || faded.diameter().PlusMinus <= sharp.diameter().PlusMinus {
		t.Errorf("a faded wall gives %+v, a sharp one %+v", faded, sharp)
	}
	coarse, size := measured(1, 5, segment.Spacing{Slice: 1.5, Row: 2, Column: 2})
	covers(t, "vessel in large voxels", size, coarse.diameter(), 22)
	if near(t, "voxel", coarse.voxel, 2, 0.01); sharp.voxel >= coarse.voxel {
		t.Errorf("small voxels give %+v, large ones %+v", sharp, coarse)
	}
	if sharp.tilt < leastTilt {
		t.Errorf("the direction is off by %.1f degrees only", sharp.tilt)
	}
}

func TestChangeWithinTheError(t *testing.T) {
	with := func(change, off float64) *Comparison {
		before, after := tapering(40, 6), tapering(40, 6+change)
		for i := range before.Stations {
			before.Stations[i].DiameterUncertainty = uncertain(1, Term{Source: SourceVoxel, PlusMinus: off})
			after.Stations[i].DiameterUncertainty = uncertain(1, Term{Source: SourceVoxel, PlusMinus: off})
		}
		c, err := Compare(before, after, CompareOptions{IntervalDays: daysPerYear / 2})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	// Both changes are above the threshold of 3 mm.
	inside, beyond := find(with(4, 3).Maximum, MeasureEquivalent), find(with(4, 1).Maximum, MeasureEquivalent)
	if inside.BeyondMeasurementError || inside.Marked || len(with(4, 3).ChangesToReview) != 0 {
		t.Errorf("a change within the error is %+v", inside)
	}
	if !beyond.BeyondMeasurementError || !beyond.Marked {
		t.Errorf("a change beyond the error is %+v", beyond)
	}
	near(t, "error of the change", beyond.Uncertainty.PlusMinus, 1.5, 0.05)
	if r := beyond.PerYear; r == nil || math.Abs(r.Value-8) > 0.3 || r.PlusMinus != 3 || r.Low != rounded(r.Value-3, 1) || r.High != rounded(r.Value+3, 1) {
		t.Errorf("the change per year is %+v", r)
	}
	// Beyond the error, but below the threshold.
	if small := find(with(2, 0.5).Maximum, MeasureEquivalent); !small.BeyondMeasurementError || small.Marked {
		t.Errorf("a small change is %+v", small)
	}
}

func TestPlaceInTheOtherSeriesCounts(t *testing.T) {
	c, err := Compare(tapering(40, 8), tapering(40, 8), CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// The diameter changes fast beside the wide part and hardly at the end.
	steep, even := find(c.Segments[4].Changes, MeasureEquivalent), find(c.Segments[0].Changes, MeasureEquivalent)
	if steep.Uncertainty.PlusMinus < 2*even.Uncertainty.PlusMinus || steep.Uncertainty.Basis[0].Source != SourceMatching {
		t.Errorf("beside the wide part %+v, at the end %+v", steep.Uncertainty, even.Uncertainty)
	}
}

package stonefacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"testing"

	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// The true size and density lie in the intervals for stones of several sizes,
// densities and places between the voxels, and for thin and thick slices.
func TestTruthInIntervals(t *testing.T) {
	for i, c := range []struct {
		radius, hu, slice, noise float64
	}{{2, 700, 3, 0}, {3, 1200, 3, 15}, {4, 500, 5, 10}, {5, 900, 1.5, 15}, {7, 1400, 5, 0}, {9, 600, 3, 20}} {
		b := adult(ball{Centre: Vec{80.3 + 0.2*float64(i), 24.6, 0.4 * float64(i)}, Radius: round(c.radius)})
		b.StoneHu, b.Noise = c.hu, c.noise
		s := segment.Spacing{Slice: c.slice, Row: 0.8, Column: 0.8}
		how := scanner(bodyphantom.Supine, s, b)
		how.From, how.To, how.Parts = Vec{45, -10, -42}, Vec{120, 60, 42}, 3
		in := inputOf(b, how)
		in.Kidney = nil
		f := analysed(t, in, Options{})
		name := fmt.Sprintf("radius %g in slices of %g mm: ", c.radius, c.slice)
		volume := 4 * math.Pi / 3 * c.radius * c.radius * c.radius
		contains(t, name+"diameter", &f.Size.LargestDiameterMm, 2*c.radius)
		contains(t, name+"left to right", &f.Size.Patient.LeftRightMm, 2*c.radius)
		contains(t, name+"front to back", &f.Size.Patient.FrontBackMm, 2*c.radius)
		contains(t, name+"head to feet", &f.Size.Patient.HeadFeetMm, 2*c.radius)
		contains(t, name+"volume", &f.Size.VolumeMm3, volume)
		contains(t, name+"volume from diameters", &f.Size.EllipsoidVolumeMm3, volume)
		for i := range f.Size.Principal {
			contains(t, name+"principal", &f.Size.Principal[i].Mm, 2*c.radius)
		}
		contains(t, name+"mean", &f.Density.MeanHu, c.hu)
		contains(t, name+"median", &f.Density.MedianHu, c.hu)
		contains(t, name+"largest", &f.Density.MaxHu, c.hu)
		if f.Density.CoreHu != nil {
			contains(t, name+"core", f.Density.CoreHu, c.hu)
		}
		if f.Density.MeanReliable && f.Density.CoreHu == nil {
			t.Error(name + "reliable without a core")
		}
	}
}

// A small focus reads less dense and says so; a large one has a core.
func TestDensity(t *testing.T) {
	small := adult(ball{Centre: Vec{80, 25, 0}, Radius: round(2)})
	how := scanner(bodyphantom.Supine, spacing, small)
	how.From, how.To, how.Parts = Vec{45, -10, -42}, Vec{120, 60, 42}, 3
	d := analysed(t, inputOf(small, how), Options{}).Density
	if d.MeanReliable || d.Bias != BiasLow || d.CoreHu != nil || d.CoreReason == "" || d.CoreRimDifferenceHu != nil || d.NoiseSdHu == nil {
		t.Errorf("a small focus: %+v", d)
	}
	large := adult(ball{Centre: Vec{80, 25, 0}, Radius: round(10)})
	large.StoneHu, large.Noise = 3071, 10
	f := analysed(t, inputOf(large, how), Options{ScaleMaxHu: 3050})
	if d = f.Density; !d.MeanReliable || d.CoreHu == nil || d.CoreRimDifferenceHu.Value <= 0 || !d.Saturated || d.CoreReason != "" {
		t.Errorf("a large focus: %+v", d)
	}
	if s := f.Size; s.Sphericity == nil || *s.Sphericity < 0.9 || s.Principal[0].Mm.Value < s.Principal[2].Mm.Value {
		t.Errorf("a ball: %+v", s)
	}
	large.Noise = 0 // the scale ends below its nominal value
	if d = analysed(t, inputOf(large, how), Options{ScaleMaxHu: 4000}).Density; !d.Saturated {
		t.Error("many equal largest values are not seen as the end of the scale")
	}
}

// A long stone has a sphericity below that of a ball and its own axes.
func TestLongStone(t *testing.T) {
	b := adult(ball{Centre: Vec{80, 25, 0}, Radius: Vec{4, 4, 14}})
	how := scanner(bodyphantom.Supine, segment.Spacing{Slice: 1, Row: 1, Column: 1}, b)
	how.From, how.To = Vec{45, -10, -42}, Vec{120, 60, 42}
	s := analysed(t, inputOf(b, how), Options{}).Size
	contains(t, "length", &s.Principal[0].Mm, 28)
	contains(t, "width", &s.Principal[2].Mm, 8)
	if math.Abs(s.Principal[0].Direction[2]) < 0.99 || s.Sphericity == nil || *s.Sphericity > 0.85 {
		t.Errorf("%+v, sphericity %v", s.Principal[0], *s.Sphericity)
	}
}

// One voxel in a scan without even tissue still has a size and a density.
func TestOneVoxel(t *testing.T) {
	b := adult(ball{Centre: Vec{79, 24, 3}, Radius: round(3)})
	how := scanner(bodyphantom.Supine, segment.Spacing{Slice: 6, Row: 6, Column: 6}, b)
	how.From, how.To = Vec{70, 15, -6}, Vec{94, 39, 12}
	in := inputOf(b, how)
	f := analysed(t, in, Options{})
	if f.Size.Voxels != 1 || f.Density.NoiseSdHu != nil || f.Size.Sphericity != nil || f.Size.SphericityReason == "" {
		t.Errorf("%+v %+v", f.Size, f.Density)
	}
	// A focus that fills the picture has nothing beside it.
	in.Focus = bodyphantom.MaskOf(in.Series, func(Vec) bool { return true })
	if f = analysed(t, in, Options{}); f.Density.BackgroundHu != measuredEdge(f) {
		t.Errorf("background %v", f.Density.BackgroundHu)
	}
}

func measuredEdge(f *Facts) float64 { return f.Size.ThresholdHu }

func TestRefusals(t *testing.T) {
	b := adult(ball{Centre: Vec{80, 25, 0}, Radius: round(4)})
	in := inputOf(b, scanner(bodyphantom.Supine, segment.Spacing{Slice: 6, Row: 3, Column: 3}, b))
	if Bytes(in) <= 0 {
		t.Error("the memory is not told")
	}
	reason := func(in Input, o Options) string {
		_, err := Analyse(t.Context(), in, o)
		var r *trunk.Refusal
		if !errors.As(err, &r) {
			t.Fatalf("%v is no refusal", err)
		}
		return r.Reason
	}
	other := in
	other.Series.Modality = "MR"
	if reason(other, Options{}) != trunk.ReasonNotCT || Bytes(other) != 0 {
		t.Error("another modality is measured")
	}
	other = in
	other.Focus = nil
	if reason(other, Options{}) != ReasonNoFocus || Bytes(other) != 0 {
		t.Error("a focus without voxels is measured")
	}
	if reason(in, Options{MaxBytes: 1000}) != trunk.ReasonTooLarge {
		t.Error("the memory is not bounded")
	}
	other.Focus, _ = segment.NewMask(segment.Dims{Slices: 1, Rows: 2, Columns: 2})
	if _, err := Analyse(t.Context(), other, Options{}); !errors.Is(err, ErrMask) {
		t.Error(err)
	}
	for _, o := range []Options{
		{SizeMarksMm: []float64{20, 10}}, {SizeMarksMm: []float64{-1}}, {PositionMark: "left"}, {FatHu: &bodycomp.Band{Min: 1, Max: 0}},
		{Models: []string{"unknown"}}, {DensityMarkHu: -1}, {Factor: 11},
	} {
		if _, err := Analyse(t.Context(), in, o); !errors.Is(err, trunk.ErrOptions) {
			t.Errorf("%+v: %v", o, err)
		}
	}
}

// A context that ends or a slice that cannot be read stops the work wherever it
// is.
func TestStops(t *testing.T) {
	b := adult(ball{Centre: Vec{80, 25, -15}, Radius: round(4)})
	b.System = []bodyphantom.Tube{{From: Vec{80, 25, -15}, To: Vec{50, 25, 0}, Radius: 5}, {From: Vec{50, 25, 0}, To: Vec{40, 20, -35}, Radius: 3}}
	in := inputOf(b, scanner(bodyphantom.Supine, segment.Spacing{Slice: 6, Row: 3, Column: 3}, b))
	in.CollectingSystem = systemOf(b, in.Series)
	stops := 0
	for left := int64(0); ; left++ {
		counted := &bodyphantom.Countdown{Context: t.Context()}
		counted.Left.Store(left)
		f, err := Analyse(counted, in, Options{})
		if err == nil {
			if _, err := json.Marshal(f); err != nil {
				t.Error(err)
			}
			break
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		stops++
	}
	if stops < 5 {
		t.Errorf("only %d places to stop", stops)
	}
	reader := in.Series.Reader.(*bodyphantom.Memory)
	for reader.FailAt = range reader.Dims.Slices {
		if _, err := Analyse(t.Context(), in, Options{}); err != nil && !errors.Is(err, bodyphantom.ErrRead) {
			t.Error(err)
		}
	}
}

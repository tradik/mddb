package aorta

import (
	"strings"
	"testing"
)

const alteredLow, alteredHigh = 90, 130 // mm, where the phantoms are altered

// inPart checks that a marked part lies where the phantom is altered.
func inPart(t *testing.T, a *Aorta, r Review, low, high float64) {
	t.Helper()
	if top, bottom := a.Stations[r.FromStation].Centre.Mm[2], a.Stations[r.ToStation].Centre.Mm[2]; top > high || bottom < low || top-bottom < (high-low)/3 {
		t.Errorf("%s is marked from %.0f to %.0f mm, want %.0f to %.0f", r.Kind, top, bottom, high, low)
	}
	z := float64(r.Box.Slices.Start+r.Box.Slices.End) / 2 * usualSpacing.Slice
	if r.Reason == "" || z < low-5 || z > high+5 || r.Centre.Mm[2] < low-5 || r.Centre.Mm[2] > high+5 {
		t.Errorf("the box of %s lies at %.0f mm, its middle at %v", r.Kind, z, r.Centre.Mm)
	}
}

func altered(p *phantom) *phantom {
	p.layerLow, p.layerHigh = alteredLow, alteredHigh
	return p
}

func TestWidening(t *testing.T) {
	for _, base := range []func() *phantom{native, enhanced} {
		p := base()
		p.bulge, p.bulgeAt, p.bulgeMm = 9, 110, 18
		a := analysed(t, p.usual(), Options{})
		got := onlyKinds(t, a, KindDiameter, KindWidening)
		inPart(t, a, got[KindDiameter], 85, 135)
		near(t, "diameter", got[KindDiameter].Value, 40, 1.5)
		near(t, "widening", got[KindWidening].Value, 40.0/22, 0.1)
		covers(t, "diameter", got[KindDiameter].Value, got[KindDiameter].Uncertainty, 40)
		covers(t, "widening", got[KindWidening].Value, got[KindWidening].Uncertainty, 40.0/22)
		if !got[KindDiameter].BeyondMeasurementError {
			t.Error("10 mm above the limit are within the error")
		}
		near(t, "adjacent diameter", *got[KindWidening].Comparison, 22, 1)
		near(t, "height of the largest diameter", a.Stations[a.Summary.MaxStation].Centre.Mm[2], 110, 5)
		near(t, "ratio in the summary", *a.Summary.MaxWideningRatio, got[KindWidening].Value, 0)
		if *a.Summary.MaxWideningStation != got[KindWidening].Station {
			t.Error("the station in the summary is another one")
		}
	}
}

func TestSmallWideningAlongTheSpine(t *testing.T) {
	// Below both limits of the diameter only the ratio counts.
	p := native()
	p.radius, p.bulge, p.bulgeAt, p.bulgeMm = 8, 5.5, 110, 15
	a := analysed(t, p.usual(), Options{})
	onlyKinds(t, a, KindWidening)
}

func TestCalcium(t *testing.T) {
	// The drawn ring is 2 mm thick, with a radius of 10 mm in its middle.
	const circumference = 2 * 3.1416 * 10
	want := circumference * 0.6 * 2 * (alteredHigh - alteredLow)
	for _, base := range []func() *phantom{native, enhanced} {
		p := altered(base())
		p.calcium = 0.6
		a := analysed(t, p.usual(), Options{})
		got := onlyKinds(t, a, KindCalcium)
		inPart(t, a, got[KindCalcium], alteredLow-5, alteredHigh+5)
		near(t, "part of the circumference", got[KindCalcium].Value, 0.6, 0.08)
		near(t, "volume by that of the drawn calcium", a.Calcium.VolumeMm3/want, 1, 0.3)
		covers(t, "volume", a.Calcium.VolumeMm3, a.Calcium.VolumeUncertainty, want)
		covers(t, "part of the circumference", got[KindCalcium].Value, got[KindCalcium].Uncertainty, 0.6)
		near(t, "volume of the mask", float64(a.CalciumMask.Count())*2*1.2*1.2, a.Calcium.VolumeMm3, 1)
		var sum float64
		for _, s := range a.Stations {
			sum += s.CalciumMm3
		}
		near(t, "sum over the stations", sum, a.Calcium.VolumeMm3, 5)
		if a.Contrast {
			if a.Calcium.Score != nil || !strings.Contains(a.Calcium.NoScoreReason, "contrast agent") {
				t.Errorf("a scan with contrast agent has the score %v: %s", a.Calcium.Score, a.Calcium.NoScoreReason)
			}
			continue
		}
		near(t, "score by volume", *a.Calcium.Score/(a.Calcium.VolumeMm3*4/3), 1, 0.02)
	}
}

func TestLayerWithoutContrastAgent(t *testing.T) {
	p := altered(enhanced())
	p.layer, p.layerHu = 7, 45
	a := analysed(t, p.usual(), Options{})
	got := onlyKinds(t, a, KindLayer)
	inPart(t, a, got[KindLayer], alteredLow-5, alteredHigh+5)
	near(t, "thickness with the wall", got[KindLayer].Value, 8.5, 1)
	if x := got[KindLayer].Centre.Mm[0]; x < drawnX+3 {
		t.Errorf("the layer lies at x %.0f, not on the left", x)
	}
	s := a.Stations[got[KindLayer].Station]
	near(t, "part of the circumference", s.Layer.Share, 0.6, 0.15)
	near(t, "outer diameter", s.EquivalentMm, 22, 1)
	near(t, "area of the blood", *s.LumenMm2, 3.1416*6*6, 25)
	covers(t, "area of the blood", *s.LumenMm2, *s.LumenMm2Uncertainty, 3.1416*6*6)
	covers(t, "thickness with the wall", got[KindLayer].Value, got[KindLayer].Uncertainty, 8.5)
}

func TestSecondChannel(t *testing.T) {
	p := altered(enhanced())
	p.radius, p.flap, p.second = 13, true, 220
	a := analysed(t, p.usual(), Options{})
	got := onlyKinds(t, a, KindChannel)
	inPart(t, a, got[KindChannel], alteredLow-5, alteredHigh+5)
	s := a.Stations[got[KindChannel].Station]
	near(t, "value in the second channel", s.SecondChannel.MeanHu, 220, 25)
	near(t, "area of the second channel", s.SecondChannel.AreaMm2, 142, 30)
	covers(t, "area of the second channel", s.SecondChannel.AreaMm2, s.SecondChannel.AreaUncertainty, 142)
	if s.SecondChannel.Centre.Mm[0] < drawnX+3 {
		t.Error("the second channel does not lie on the left")
	}
}

func TestDenseLayer(t *testing.T) {
	p := altered(native())
	p.layer, p.layerHu = 5, 74
	a := analysed(t, p.usual(), Options{})
	got := onlyKinds(t, a, KindDense)
	inPart(t, a, got[KindDense], alteredLow-5, alteredHigh+5)
	near(t, "difference to the blood", got[KindDense].Value, 28, 8)
	if got[KindDense].Centre.Mm[0] < drawnX+3 {
		t.Error("the dense layer does not lie on the left")
	}
}

func TestGas(t *testing.T) {
	for _, base := range []func() *phantom{native, enhanced} {
		p := altered(base())
		p.gas = true
		a := analysed(t, p.usual(), Options{})
		got := onlyKinds(t, a, KindGas)
		inPart(t, a, got[KindGas], alteredLow-5, alteredHigh+5)
		near(t, "area", got[KindGas].Value, 19.6, 6)
		covers(t, "area", got[KindGas].Value, got[KindGas].Uncertainty, 19.6)
		near(t, "x", got[KindGas].Centre.Mm[0], drawnX+7, 1.5)
	}
}

func TestMuscleBesideTheVessel(t *testing.T) {
	p := altered(native())
	p.muscle = 9
	a := analysed(t, p.usual(), Options{})
	got := onlyKinds(t, a, KindBoundary)
	inPart(t, a, got[KindBoundary], alteredLow-7, alteredHigh+7)
	if limit := got[KindBoundary].Comparison; limit == nil || *limit < 25 {
		t.Errorf("the largest possible diameter is %v", limit)
	}
	middle := a.Stations[got[KindBoundary].Station]
	covers(t, "diameter in the muscle", middle.EquivalentMm, middle.DiameterUncertainty, 22)
	if clear := a.Stations[len(a.Stations)-6]; middle.DiameterUncertainty.PlusMinus < 1.5*clear.DiameterUncertainty.PlusMinus {
		t.Errorf("the error in the muscle is %+v, beside it %+v", middle.DiameterUncertainty, clear.DiameterUncertainty)
	}
	if a.Summary.ClearMm > a.Summary.LengthMm-20 {
		t.Errorf("%.0f of %.0f mm are clear", a.Summary.ClearMm, a.Summary.LengthMm)
	}
	// With contrast agent the blood shows where the muscle ends.
	p = altered(enhanced())
	p.muscle = 9
	a = analysed(t, p.usual(), Options{})
	onlyKinds(t, a)
	near(t, "largest diameter", a.Summary.MaxMm, 22, 2)
}

func TestOwnThresholds(t *testing.T) {
	a := analysed(t, native().usual(), Options{MaxAbdominalMm: 20, MaxIliacMm: 12, MaxThoracicMm: 21, Spine: labelled()})
	onlyKinds(t, a, KindDiameter, KindIliac)
	if !a.ZonesCertain || a.ZoneBasis != BasisVertebrae || a.Stations[len(a.Stations)-1].Level != "L4" {
		t.Errorf("zones come from %s, the last level is %q", a.ZoneBasis, a.Stations[len(a.Stations)-1].Level)
	}
	last := a.PlacesToReview[len(a.PlacesToReview)-1]
	if last.Kind != KindIliac || last.Station != -1 || last.Box.Slices.End <= last.Box.Slices.Start {
		t.Errorf("the iliac artery is marked as %+v", last)
	}
	if len(a.PlacesToReview) != 4 {
		t.Errorf("%d places are marked, want a thoracic, an abdominal and two iliac ones", len(a.PlacesToReview))
	}
}

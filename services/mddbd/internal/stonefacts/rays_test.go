package stonefacts

import (
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/segment"
)

// The distances hold for every way to lie, with arms and a table beside the
// body, on both sides.
func TestSkinDistance(t *testing.T) {
	for name, how := range map[string]bodyphantom.Lying{
		"supine": bodyphantom.Supine, "prone": bodyphantom.Prone, "left side down": bodyphantom.LeftDown, "right side down": bodyphantom.RightDown,
	} {
		for side, x := range map[string]float64{SideLeft: 80, SideRight: -80} {
			b := adult(ball{Centre: Vec{x, 25, 3}, Radius: round(5)})
			b.Arms, b.Table, b.Noise = true, true, 10
			s := scanner(how, segment.Spacing{Slice: 3, Row: 1.5, Column: 1.5}, b)
			s.From, s.To = Vec{-240, -130, -42}, Vec{240, 170, 42}
			f := analysed(t, inputOf(b, s), Options{})
			d := f.SkinDistance
			if f.Side != side || len(d.Rays) != 3 || d.MeanMm == nil {
				t.Fatalf("%s: side %s, %+v", name, f.Side, d)
			}
			mean := 0.0
			for i, r := range d.Rays {
				turn := r.AngleDegrees * math.Pi / 180
				truth := toSkin(b, b.Stones[0].Centre, Vec{math.Copysign(math.Cos(turn), x), math.Sin(turn)})
				mean += truth / 3
				contains(t, name+" "+side, r.DistanceMm, truth)
				if math.Abs(r.DistanceMm.Value-truth) > 2 {
					t.Errorf("%s %s: ray %d is %v, want %.1f", name, side, i, r.DistanceMm.Value, truth)
				}
				if sum := r.FocusMm + r.FatMm + r.SoftTissueMm + r.BoneMm + r.GasMm; math.Abs(sum-truth) > 3 || r.CrossesBone || math.Abs(r.FocusMm-5) > 1.6 {
					t.Errorf("%s %s: passes %.1f mm of %.1f: %+v", name, side, sum, truth, r)
				}
			}
			contains(t, name+" mean", d.MeanMm, mean)
			if *d.SpreadMm <= 0 {
				t.Error("no spread")
			}
		}
	}
}

// Bone and gas on a ray are told.
func TestWhatRaysPass(t *testing.T) {
	b := adult(ball{Centre: Vec{50, 25, 0}, Radius: round(4)})
	b.Kidneys[0] = ball{Centre: Vec{45, 25, 0}, Radius: Vec{20, 20, 30}}
	b.Ribs = []ball{{Centre: Vec{128, 25, 0}, Radius: Vec{5, 20, 20}}}
	b.Bubbles = []ball{{Centre: Vec{72, 47, 0}, Radius: Vec{6, 6, 20}}}
	in := inputOf(b, scanner(bodyphantom.Supine, spacing, b))
	rays := analysed(t, in, Options{}).SkinDistance.Rays
	if r := rays[0]; !r.CrossesBone || r.Bone != BoneOther || math.Abs(r.BoneMm-10) > 2 {
		t.Errorf("a rib: %+v", r)
	}
	if r := rays[1]; r.CrossesBone || math.Abs(r.GasMm-12) > 2 || r.FatMm < 20 {
		t.Errorf("gas: %+v", r)
	}
	// From the other side of the spine a ray passes through it.
	in.Side = SideRight
	if r := analysed(t, in, Options{}).SkinDistance.Rays[1]; r.CrossesBone && r.Bone != BoneSpine {
		t.Errorf("%+v", r)
	}
	b.Stones[0].Centre, b.Kidneys[0].Centre = Vec{30, 25, 0}, Vec{36, 20, 0}
	in = inputOf(b, scanner(bodyphantom.Supine, spacing, b))
	in.Side = SideRight
	if r := analysed(t, in, Options{}).SkinDistance.Rays[1]; !r.CrossesBone || r.Bone != BoneSpine {
		t.Errorf("the spine: %+v", r)
	}
}

// Where the scanned field ends inside the body there is no distance, and none
// without a trunk.
func TestNoSkin(t *testing.T) {
	b := adult(ball{Centre: Vec{80, 25, 0}, Radius: round(5)})
	how := scanner(bodyphantom.Supine, spacing, b)
	how.From, how.To = Vec{-140, -120, -42}, Vec{140, 120, 42}
	d := analysed(t, inputOf(b, how), Options{}).SkinDistance
	if d.Rays[0].Reason != ReasonSkinOutsideField || d.Rays[0].DistanceMm != nil || d.Rays[2].DistanceMm == nil || d.MeanMm != nil || d.Reason != ReasonNotAllRays {
		t.Errorf("a cut-off body: %+v", d)
	}
	b.FatMm, b.HalfWide, b.HalfDeep, b.Wall, b.SkinMm = 1, 1, 1, 1, 1
	in := inputOf(b, how)
	in.Focus = bodyphantom.MaskOf(in.Series, inBall(b.Stones[0]))
	if f := analysed(t, in, Options{}); f.SkinDistance.Reason != ReasonNoTrunk || f.Side != SideLeft {
		t.Errorf("without a body: %+v", f.SkinDistance)
	}
}

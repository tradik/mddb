package entheses

import (
	"context"
	"testing"
)

// The threshold is high when contrast agent is not stated, and a thin outline of a
// bone would fall into pieces at it.
func TestThinBonesAreNotFoci(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.contrast = nil
	for _, out := range []float64{-1, 1} {
		ph.more = append(ph.more,
			capsule{Vec{68 * out, -12, 5}, Vec{3 * out, -45, -10}, 8, 380}, // the pubic bone, with patches that are denser
			capsule{Vec{60 * out, -16, 3}, Vec{8 * out, -43, -9}, 5.5, 20},
			capsule{Vec{45 * out, -31, 0}, Vec{8 * out, -49, -8}, 2, boneHu},
			ball(Vec{140 * out, 15, -15}, 13, -60))
	}
	if out := ph.analysed(t, fine); len(out.Foci) != 0 || out.ThresholdHu != denseWithContrast {
		t.Errorf("threshold %v, foci %+v", out.ThresholdHu, out.Foci)
	}
}

// What follows a bone over a length typical of bones is bone, and a short piece at the
// same place is a focus.
func TestDenseTissueAlongABone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		halfMm float64
		foci   int
	}{"long": {20, 0}, "short": {6, 1}} {
		ph := normal()
		ph.more = []capsule{{Vec{-c.halfMm, -62, -8}, Vec{c.halfMm, -62, -8}, 2.5, calciumHu}} // in front of the symphysis
		out, err := Analyse(context.Background(), Input{Series: ph.scan(), ContrastAgent: ph.contrast}, Options{MaxDistanceMm: 40, cellMm: fine})
		if err != nil || len(out.Foci) != c.foci {
			t.Errorf("%s: %v, foci %+v", name, err, out.Foci)
		}
	}
}

// A long low crest on a bone belongs to it.
func TestACrestOfABoneIsNoOutgrowth(t *testing.T) {
	t.Parallel()
	ph := normal()
	for y := -48.0; y >= -62; y -= 2 { // a thin sheet that stands out in front of the symphysis
		ph.more = append(ph.more, capsule{Vec{-20, y, -10}, Vec{20, y, -10}, 1.6, boneHu})
	}
	if out := ph.analysed(t, fine); len(out.Foci) != 0 {
		t.Errorf("foci %+v", out.Foci)
	}
}

// A vessel filled with contrast agent is as large as a bone and is none.
func TestCalciumInAFilledVesselIsAFocus(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.contrast = new(true)
	ph.more = []capsule{{Vec{72, -52, -60}, Vec{72, -52, 20}, 6, 280}, ball(Vec{72, -50, 2}, 3.5, 900)}
	only(t, ph.analysed(t, fine), KindVascular)
}

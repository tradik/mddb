package stonefacts

import (
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

type tube = bodyphantom.Tube

func inTube(t tube, p Vec) bool {
	along := Vec{t.To[0] - t.From[0], t.To[1] - t.From[1], t.To[2] - t.From[2]}
	at, long := 0.0, 0.0
	for i := range p {
		at, long = at+along[i]*(p[i]-t.From[i]), long+along[i]*along[i]
	}
	at = max(0, min(1, at/long))
	sum := 0.0
	for i := range p {
		off := p[i] - t.From[i] - at*along[i]
		sum += off * off
	}
	return sum <= t.Radius*t.Radius
}

func systemOf(b *bodyphantom.Body, s spine.Series) *segment.Mask {
	return bodyphantom.MaskOf(s, func(p Vec) bool {
		for _, t := range b.System {
			if inTube(t, p) {
				return true
			}
		}
		return false
	})
}

// drained is a kidney with a stone in a lower calyx, a neck of 5 mm width, a
// renal pelvis and the start of the ureter.
func drained() *bodyphantom.Body {
	b := adult(ball{Centre: Vec{84, 25, -22}, Radius: round(3)})
	b.System = []tube{
		{From: Vec{84, 25, -22}, To: Vec{80, 25, -18}, Radius: 5},  // calyx
		{From: Vec{80, 25, -18}, To: Vec{66, 25, -4}, Radius: 2.5}, // neck
		{From: Vec{62, 25, 0}, To: Vec{58, 25, 0}, Radius: 8},      // renal pelvis
		{From: Vec{55, 25, -4}, To: Vec{45, 25, -40}, Radius: 2.5}, // ureter
		{From: Vec{66, 25, 8}, To: Vec{75, 25, 20}, Radius: 2.5},   // an upper calyx
	}
	return b
}

func drainedInput(b *bodyphantom.Body) Input {
	how := scanner(bodyphantom.Supine, segment.Spacing{Slice: 1, Row: 1, Column: 1}, b)
	how.From, how.To = Vec{30, -5, -42}, Vec{120, 55, 42}
	in := inputOf(b, how)
	in.CollectingSystem = systemOf(b, in.Series)
	return in
}

func TestCollecting(t *testing.T) {
	b := drained()
	in := drainedInput(b)
	c := analysed(t, in, Options{}).CollectingSystem
	// A neck that is narrowest at the pelvis is as long as one that is even.
	b.System[1] = tube{From: Vec{80, 25, -18}, To: Vec{73, 25, -11}, Radius: 2.7}
	b.System = append(b.System, tube{From: Vec{73, 25, -11}, To: Vec{66, 25, -4}, Radius: 2.5})
	if v := analysed(t, drainedInput(b), Options{}).CollectingSystem.NeckLengthMm; v == nil || math.Abs(v.Value-c.NeckLengthMm.Value) > 3 {
		t.Errorf("the length of an uneven neck is %+v, of an even one %+v", v, c.NeckLengthMm)
	}
	if c.Reason != "" || c.NeckReason != "" {
		t.Fatalf("not measured: %q %q", c.Reason, c.NeckReason)
	}
	contains(t, "neck width", c.NeckWidthMm, 5)
	// The axis of the ureter leads from the middle of the pelvis to 30 mm away.
	calyx, ureter := Vec{4, 0, -4}, Vec{-11.5, 0, -27.4}
	cosine := (calyx[0]*ureter[0] + calyx[2]*ureter[2]) / math.Hypot(calyx[0], calyx[2]) / math.Hypot(ureter[0], ureter[2])
	contains(t, "angle", c.AngleDegrees, math.Acos(cosine)*180/math.Pi)
	if n := c.NeckLengthMm.Value; n < 8 || n > 20 {
		t.Errorf("neck length %v", n)
	}
	if n := c.ToOutletMm.Value; n < 35 || n > 60 || len(c.Path) < 5 || len(c.Neck) < 2 {
		t.Errorf("way out %v over %d places", n, len(c.Path))
	}
}

func TestCollectingReasons(t *testing.T) {
	b := drained()
	in := drainedInput(b)
	system := in.CollectingSystem
	reason := func() Collecting { return analysed(t, in, Options{}).CollectingSystem }
	in.CollectingSystem = nil
	if reason().Reason != ReasonNoCollecting {
		t.Error("measured without an outline")
	}
	in.CollectingSystem = bodyphantom.MaskOf(in.Series, func(p Vec) bool { return inTube(b.System[3], p) })
	if reason().Reason != ReasonNotInCollecting {
		t.Error("measured for a focus outside")
	}
	in.CollectingSystem = bodyphantom.MaskOf(in.Series, func(p Vec) bool { return inTube(b.System[0], p) || inTube(b.System[1], p) || inTube(b.System[2], p) })
	if r := reason().Reason; r != ReasonNoUreter {
		t.Errorf("without a ureter: %q", r)
	}
	// Without a kidney the third is not known.
	in.CollectingSystem, in.Kidney = system, nil
	if c := reason(); c.NeckReason != ReasonNotLower || c.ToOutletMm == nil {
		t.Errorf("without a kidney: %+v", c)
	}
	// A calyx as wide as its way to the pelvis has no neck.
	b.System[0].Radius = 2.5
	b.Stones[0].Radius = round(2)
	if c := analysed(t, drainedInput(b), Options{}).CollectingSystem; c.NeckReason != ReasonNoNeck || c.AngleDegrees != nil {
		t.Errorf("without a neck: %+v", c)
	}
}

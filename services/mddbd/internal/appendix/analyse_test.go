package appendix

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/bowel"
)

func reasonCodes(out *Appendix) (codes []string) {
	for _, r := range out.Reasons {
		codes = append(codes, r.Code)
	}
	return codes
}

func TestFindsATubeWithFluid(t *testing.T) {
	t.Parallel()
	out := normal().analysed(t, Options{ReviewDiameterMm: 5})
	if out.Status != StatusFound || out.Confidence < 0.8 || out.OtherCandidates != 0 || len(out.Reasons) != 0 {
		t.Fatalf("status %s, confidence %v, reasons %v", out.Status, out.Confidence, out.Reasons)
	}
	if truth := 2 * (tubeInner + tubeWall); !holds(out.LargestDiameterMm, truth) {
		t.Errorf("diameter %+v, drawn %v", out.LargestDiameterMm, truth)
	}
	line := course()
	if !holds(out.LengthMm, length(line)) {
		t.Errorf("length %+v, drawn %v", out.LengthMm, length(line))
	}
	if d := trunk.Length(trunk.Minus(out.Tip.Mm, line[len(line)-1])); d > 6 {
		t.Errorf("the tip is %.1f mm off", d)
	}
	if out.Content.FluidShare < 0.8 || out.Wall.ThicknessMm != nil || out.Wall.Reason != WallNoLumen {
		t.Errorf("content %+v, wall %+v", out.Content, out.Wall)
	}
	if out.Fat.Raised == nil || *out.Fat.Raised || !out.FreeFluid.Assessed || len(out.FreeFluid.Pockets) != 0 {
		t.Errorf("fat %+v, fluid %+v", out.Fat, out.FreeFluid)
	}
	if len(out.PlacesToReview) != 1 || out.PlacesToReview[0].Kind != KindDiameter || !strings.Contains(out.PlacesToReview[0].Reasons[0], "beyond") {
		t.Errorf("places %+v", out.PlacesToReview)
	}
	if !slices.Contains(out.Limits, "No result of this analysis means that the appendix is healthy.") || !strings.Contains(out.Statement, "do not say whether it is healthy") {
		t.Errorf("the result does not say what it does not mean: %s", out.Statement)
	}
}

func TestLimitWithinTheErrorSaysSo(t *testing.T) {
	t.Parallel()
	out := normal().analysed(t, Options{ReviewDiameterMm: 7.2})
	if len(out.PlacesToReview) != 1 || !strings.Contains(out.PlacesToReview[0].Reasons[0], "within the measurement error") {
		t.Errorf("places %+v", out.PlacesToReview)
	}
}

func TestGasShowsLumenAndWall(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.pipes[1].inner, ph.pipes[1].wall, ph.pipes[1].content = 3, 3, airHu
	out := ph.analysed(t, Options{})
	if out.Status != StatusFound || out.Content.GasShare < 0.7 {
		t.Fatalf("status %s, content %+v", out.Status, out.Content)
	}
	if !holds(out.Wall.ThicknessMm, 3) {
		t.Errorf("wall %+v", out.Wall)
	}
	if !holds(out.LargestDiameterMm, 12) {
		t.Errorf("diameter %+v", out.LargestDiameterMm)
	}
}

func TestAThinWallIsNotGiven(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.pipes[1].inner, ph.pipes[1].wall, ph.pipes[1].content = 3, 1, airHu
	if out := ph.analysed(t, Options{}); out.Wall.ThicknessMm != nil || out.Wall.Reason != WallTooThin {
		t.Errorf("status %s, wall %+v", out.Status, out.Wall)
	}
}

func TestDenseObjectInTheLumen(t *testing.T) {
	t.Parallel()
	ph := normal()
	at := trunk.Along(course()[1], trunk.Minus(course()[2], course()[1]), 0.5)
	ph.pipes[1].inner = 3
	ph.balls = []ball{{at, 2.5, stoneHu}}
	out := ph.analysed(t, Options{})
	if len(out.DenseContent) != 1 || out.DenseContent[0].Kind != KindAppendicolith || len(out.PlacesToReview) != 1 {
		t.Fatalf("dense %+v, places %+v", out.DenseContent, out.PlacesToReview)
	}
	d := out.DenseContent[0]
	if !holds(&d.DiametersMm[0], 5) || trunk.Length(trunk.Minus(d.Centre.Mm, at)) > 1 || d.MaxHu.Value < 700 {
		t.Errorf("object %+v", d)
	}
}

func TestContrastAgentInTheLumenIsNoStone(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.pipes[1].inner, ph.pipes[1].content = 3, 500
	out := ph.analysed(t, Options{})
	if len(out.DenseContent) == 0 || out.DenseContent[0].Kind != KindDense || out.passes(checkVessel) {
		t.Errorf("status %s, dense %+v", out.Status, out.DenseContent)
	}
}

func (out *Appendix) passes(name string) bool {
	return slices.ContainsFunc(out.Checks, func(k Check) bool { return k.Name == name && k.Passed })
}

func TestDenseFatAroundTheTube(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.under = &pipe{line: course(), inner: 14, content: -70}
	out := ph.analysed(t, Options{})
	if out.Fat.Raised == nil || !*out.Fat.Raised || !holds(out.Fat.DifferenceHu, 35) {
		t.Fatalf("status %s, fat %+v", out.Status, out.Fat)
	}
	if n := len(out.PlacesToReview); n != 1 || out.PlacesToReview[0].Kind != KindFat {
		t.Errorf("places %+v", out.PlacesToReview)
	}
}

func TestFluidNearTheTube(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.balls = []ball{{Vec{-60, 22, -40}, 8, juiceHu}}
	ph.pipes = append(ph.pipes, &pipe{[]Vec{{-40, 12, -30}, {-28, 14, -30}}, 6, 3, juiceHu})
	out := ph.analysed(t, Options{})
	if len(out.FreeFluid.Pockets) != 1 || out.FreeFluid.InLoops != 1 {
		t.Fatalf("status %s, fluid %+v", out.Status, out.FreeFluid)
	}
	if p := out.FreeFluid.Pockets[0]; !holds(&p.VolumeMl, 4.0/3*math.Pi*0.512) || !holds(&p.MeanHu, juiceHu) {
		t.Errorf("pocket %+v", p)
	}
	if !slices.ContainsFunc(out.PlacesToReview, func(p PlaceToReview) bool { return p.Kind == KindFluid }) {
		t.Errorf("places %+v", out.PlacesToReview)
	}
}

func TestNotFoundOnlyWhereItWouldShow(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.pipes = ph.pipes[:1]
	out := ph.analysed(t, Options{})
	if out.Status != StatusNotFound || !strings.Contains(out.Statement, "does not mean") || out.LengthMm != nil || out.FreeFluid.Assessed {
		t.Fatalf("status %s: %s", out.Status, out.Statement)
	}
	ph.contrast = new(false)
	out = ph.analysed(t, Options{})
	if out.Status != StatusNotAssessable || !slices.Contains(reasonCodes(out), ReasonNoContrast) {
		t.Errorf("without contrast agent: status %s, reasons %v", out.Status, reasonCodes(out))
	}
}

func TestWeakScansAreUncertain(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*phantom)
		status string
		code   string
	}{
		"contrast agent not stated": {func(ph *phantom) { ph.contrast = nil }, StatusUncertain, ReasonContrastSilent},
		"no contrast agent":         {func(ph *phantom) { ph.contrast = new(false) }, StatusUncertain, ReasonNoContrast},
		"scan ends":                 {func(ph *phantom) { ph.low[2], ph.pipes = -40, ph.pipes[:1] }, StatusNotAssessable, ReasonScanEnds},
		"no fat":                    {func(ph *phantom) { ph.base = softHu }, StatusNotAssessable, ReasonLittleFat},
		"thick slices":              {func(ph *phantom) { ph.voxel.Slice, ph.thick = 5, 5 }, StatusNotAssessable, ReasonCoarse},
		"overlapping thick slices":  {func(ph *phantom) { ph.thick = 5 }, StatusNotAssessable, ReasonCoarse},
		"large pixels":              {func(ph *phantom) { ph.voxel.Row, ph.voxel.Column = 1.5, 1.5 }, StatusNotAssessable, ReasonCoarse},
	} {
		t.Run(name, func(t *testing.T) {
			ph := normal()
			c.change(ph)
			out := ph.analysed(t, Options{})
			if out.Status != c.status || !slices.Contains(reasonCodes(out), c.code) || out.Statement != statements[c.status] {
				t.Errorf("status %s, reasons %v", out.Status, reasonCodes(out))
			}
			if out.Status == StatusUncertain && (out.Position.Name != nil || out.Position.Reason == "" || len(out.Warnings) == 0) {
				t.Errorf("position %+v, warnings %v", out.Position, out.Warnings)
			}
		})
	}
}

func TestWithoutCaecum(t *testing.T) {
	t.Parallel()
	ph := normal()
	for name, change := range map[string]func(*Input){
		"no bowel result": func(in *Input) { in.Bowel = nil },
		"only small bowel": func(in *Input) {
			in.Bowel.Segments = in.Bowel.Segments[:1]
		},
		"a place without gas": func(in *Input) {
			for i := range in.Bowel.Segments[1].Centreline {
				in.Bowel.Segments[1].Centreline[i].Place.Mm[1] += 200
			}
		},
	} {
		in := ph.input()
		change(&in)
		out, err := Analyse(context.Background(), in, Options{})
		if err != nil || out.Status != StatusNotAssessable || !slices.Contains(reasonCodes(out), ReasonNoCaecum) || out.Caecum != nil {
			t.Errorf("%s: %v, %+v", name, err, out)
		}
	}
	in := ph.input()
	in.Bowel = nil
	if Bytes(in) != 0 {
		t.Error("memory without a caecum")
	}
}

func TestTheClassOfTheBowelIsNamed(t *testing.T) {
	t.Parallel()
	in := normal().input()
	in.Bowel.Segments[1].Class = bowel.ClassUndetermined
	in.Spine = nil // the middle of the field is then the middle of the body
	out, err := Analyse(context.Background(), in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Caecum != nil && out.Caecum.Basis != BasisUndetermined {
		t.Errorf("caecum %+v", out.Caecum)
	}
}

func TestPosition(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		line  []Vec
		names []string
		want  string
	}{
		"behind":  {[]Vec{{caecumX, 12, -18}, {caecumX, 30, -8}, {caecumX, 31, 30}}, []string{"L5"}, PositionRetrocaecal},
		"pelvic":  {course(), []string{"L5"}, PositionPelvic},
		"below":   {[]Vec{{caecumX, 0, -18}, {caecumX, 0, -30}, {caecumX + 8, 0, -45}, {caecumX + 8, 0, -58}}, []string{"L5", "S1", "S2", "S3", "S4"}, PositionSubcaecal},
		"beside":  {[]Vec{{caecumX + 16, 0, -8}, {caecumX + 34, 0, 0}, {caecumX + 34, 0, 40}}, []string{"L5", "S1", "S2", "S3", "S4"}, ""},
		"unnamed": {course(), []string{"L4"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			ph := normal()
			ph.pipes[1].line, ph.names = c.line, c.names
			if len(c.names) == 5 { // L5 far below
				ph.names = []string{"L1", "L2", "L3", "L4", "L5"}
			}
			out := ph.analysed(t, Options{})
			if got := out.Position; c.want == "" && (got.Name != nil || got.Reason == "") || c.want != "" && (got.Name == nil || *got.Name != c.want) {
				t.Errorf("status %s, position %+v %s, base %v tip %v", out.Status, got.Name, got.Reason, out.Base, out.Tip)
			}
		})
	}
}

func TestOtherTubesMakeItUncertain(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.pipes = append(ph.pipes, &pipe{[]Vec{{caecumX, -10, -14}, {caecumX - 8, -20, -30}, {caecumX - 20, -28, -60}}, tubeInner, tubeWall, juiceHu})
	out := ph.analysed(t, Options{})
	if out.Status != StatusUncertain || out.OtherCandidates != 1 || len(out.Warnings) == 0 {
		t.Errorf("status %s, others %d, warnings %v", out.Status, out.OtherCandidates, out.Warnings)
	}
}

func TestAWideLoopIsNoAppendix(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.pipes[1].inner = 12
	if out := ph.analysed(t, Options{}); out.Status != StatusNotFound {
		t.Errorf("status %s, diameter %+v", out.Status, out.LargestDiameterMm)
	}
}

func TestATubeIntoALoopDoesNotEndBlind(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.pipes = append(ph.pipes, &pipe{[]Vec{{-37, 0, -47}, {-37, 30, -47}}, 12, 2, juiceHu})
	if out := ph.analysed(t, Options{}); out.Status == StatusFound {
		t.Errorf("checks %+v", out.Checks)
	}
}

func TestRefusesAndFails(t *testing.T) {
	t.Parallel()
	in := normal().input()
	var refusal *trunk.Refusal
	if _, err := Analyse(context.Background(), in, Options{MaxBytes: 1 << 20}); !errors.As(err, &refusal) || refusal.Reason != trunk.ReasonTooLarge {
		t.Errorf("little memory: %v", err)
	}
	if need := Bytes(in); need < 1<<20 {
		t.Errorf("needs %d", need)
	}
	if _, err := Analyse(context.Background(), in, Options{MaxDiameterMm: -1}); !errors.Is(err, ErrOptions) {
		t.Errorf("options: %v", err)
	}
	mr := in
	mr.Series.Modality = "MR"
	if _, err := Analyse(context.Background(), mr, Options{}); !errors.As(err, &refusal) || Bytes(mr) != 0 {
		t.Errorf("no CT: %v", err)
	}
	memory := in.Series.Reader.(*bodyphantom.Memory)
	for _, slice := range []int{30, 2} { // the caecum, and what only the search around it reads
		memory.FailAt = slice
		if _, err := Analyse(context.Background(), in, Options{}); err == nil {
			t.Errorf("slice %d cannot be read, but there is no error", slice)
		}
	}
	memory.FailAt = -1
	for n := 0; n < 400; n += 1 + n/6 {
		ctx := &bodyphantom.Countdown{Context: context.Background()}
		ctx.Left.Store(int64(n))
		if _, err := Analyse(ctx, in, Options{}); err == nil {
			if n < 10 {
				t.Errorf("done after %d looks", n)
			}
			return
		}
	}
}

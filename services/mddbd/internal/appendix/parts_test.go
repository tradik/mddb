package appendix

import (
	"context"
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
	"mddb/internal/segment"
)

// box is a small scene without a caecum nearby, drawn by a phantom.
func box(t *testing.T, ph *phantom) *scene {
	t.Helper()
	ph.voxel, ph.thick = segment.Spacing{Slice: 1, Row: 1, Column: 1}, 1
	s := ph.scan()
	g, err := trunk.NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	view, err := closeup.New(context.Background(), s, g, ph.low, ph.high, cellMm)
	if err != nil {
		t.Fatal(err)
	}
	out := &scene{
		View: view, caecum: &caecum{content: view, inside: make([]bool, view.Grid.Count())}, fat: fatHu, soft: softHu, middle: (fatHu + softHu) / 2,
		denseHu: DefaultDenseHu, maxDiameterMm: DefaultMaxDiameterMm, noise: 1, off: make([]float32, view.Grid.Count()), solid: make([]bool, view.Grid.Count()),
	}
	for i, hu := range view.Hu {
		out.off[i], out.solid[i] = 1e6, float64(hu) >= out.middle
	}
	return out
}

func small(base float64) *phantom {
	return &phantom{low: Vec{-20, -20, -20}, high: Vec{20, 20, 20}, base: base}
}

func all(s *scene, holds func(p Vec) bool) (part []int32) {
	for i := range s.Hu {
		if holds(s.Place(i)) {
			part = append(part, int32(i))
		}
	}
	return part
}

func TestTheOrderOfCandidates(t *testing.T) {
	t.Parallel()
	make := func(blind bool, share, length float64) *candidate {
		return &candidate{checks: []Check{{Name: checkBlind, Passed: blind}}, share: share, length: length}
	}
	for _, pair := range [][2]*candidate{
		{make(true, 0.6, 20), make(false, 0.9, 80)}, {make(true, 0.9, 20), make(true, 0.8, 80)}, {make(true, 0.9, 50), make(true, 0.9, 40)},
	} {
		if byLikeness(pair[0], pair[1]) >= 0 || byLikeness(pair[1], pair[0]) <= 0 {
			t.Errorf("%+v must come before %+v", pair[0], pair[1])
		}
	}
	if weak := (&candidate{share: 0.4}); weak.status() != "" {
		t.Error("a tube with few checks passed is reported")
	}
}

func TestStrandsOfNoiseAreNoTube(t *testing.T) {
	t.Parallel()
	s := box(t, small(fatHu))
	tissue := &front{cells: all(s, func(p Vec) bool { return p[2] < -19 })}
	if got := s.tissue([]*front{tissue}); len(got) != 0 {
		t.Error("fat counts as tissue")
	}
	if hu := s.middleHu(&front{cells: tissue.cells, centre: Vec{0, 0, 19}, diameter: 4}); hu != softHu {
		t.Errorf("a bent front has %v HU in its middle", hu)
	}
}

func TestCutWithoutAnEdge(t *testing.T) {
	t.Parallel()
	s := box(t, small(airHu))
	if st := s.cut(Vec{}, Vec{0, 0, 1}, 8); st.DiameterMm != nil || st.EdgeShare != 0 || st.Content != ContentGas {
		t.Errorf("in air: %+v", st)
	}
	s = box(t, small(softHu))
	st := s.cut(Vec{}, Vec{0, 0, 1}, 8)
	if st.DiameterMm != nil || st.EdgeShare != 0 {
		t.Errorf("in tissue: %+v", st)
	}
	out := &Appendix{}
	s.largest([]Station{st, st, st, st}, out)
	if out.LargestDiameterMm != nil {
		t.Error("a diameter without an edge")
	}
	if w := s.wall([]Station{st, st}); w.Reason != WallNoOuter {
		t.Errorf("wall %+v", w)
	}
	if mm, ok := s.inner(Vec{}, Vec{1, 0, 0}, ray{peak: 500, at: 3}, softHu); !ok || mm != 3 {
		t.Errorf("the inner edge lies at the peak when nothing rises before it: %v %v", mm, ok)
	}
	if d := direction([]Vec{{1, 1, 1}, {1, 1, 1}}, 0); trunk.Length(d) != 1 {
		t.Errorf("direction of a point: %v", d)
	}
}

func TestFatNeedsEnoughAround(t *testing.T) {
	t.Parallel()
	s := box(t, small(softHu))
	away := make([]float32, len(s.Hu))
	for i := range away {
		away[i] = 25
	}
	reference := measured.New(-105, 0)
	if f := s.fatAround(away, &reference); f.Raised != nil || f.Reason != reasonFewFat {
		t.Errorf("without fat: %+v", f)
	}
	s = box(t, small(fatHu))
	if f := s.fatAround(away, nil); f.AroundHu == nil || f.Raised != nil || f.Reason != reasonNoRef {
		t.Errorf("without a reference: %+v", f)
	}
}

func TestSmallAndLongDenseObjects(t *testing.T) {
	t.Parallel()
	ph := small(softHu)
	ph.balls = []ball{{Vec{10, 10, 10}, 0.5, stoneHu}, {Vec{-10, -10, -10}, 1.5, stoneHu}}
	ph.pipes = []*pipe{{line: []Vec{{0, 0, -15}, {0, 0, 15}}, inner: 1.5, content: stoneHu}}
	s := box(t, ph)
	whole := make([]bool, len(s.Hu))
	for i := range whole {
		whole[i] = true
	}
	s.SliceMm = 2.5 // of 1 mm steps
	out := &Appendix{Status: StatusUncertain, Centreline: []Station{{Place: s.Where(Vec{})}}}
	s.denseObjects(whole, out)
	kinds := map[string]int{}
	for _, d := range out.DenseContent {
		kinds[d.Kind]++
		if d.Confidence >= mostConfidence*0.7 {
			t.Errorf("confidence %v although the tube is uncertain: %v", d.Confidence, d.Reasons)
		}
	}
	if kinds[KindDense] != 1 || kinds[KindAppendicolith] < 1 || out.appendicoliths() != kinds[KindAppendicolith] {
		t.Errorf("kinds %v", kinds)
	}
}

func TestFluidAtTheBorderOfTheView(t *testing.T) {
	t.Parallel()
	ph := small(fatHu)
	ph.balls = []ball{{Vec{0, 0, 9}, 9.5, juiceHu}}
	s := box(t, ph)
	away := make([]float32, len(s.Hu))
	for i := range away {
		away[i] = 100
	}
	if f := s.freeFluid(away); len(f.Pockets) != 1 || f.Pockets[0].DistanceMm != 10 {
		t.Errorf("fluid %+v", f)
	}
}

func TestMedianOfNothing(t *testing.T) {
	t.Parallel()
	if !math.IsNaN(median(nil)) || median([]float64{3, 1, 2, 10}) != 2.5 {
		t.Error("median")
	}
}

func TestAStoolFilledPartBelowBelongsToTheCaecum(t *testing.T) {
	t.Parallel()
	ph := normal()
	ph.low[2], ph.voxel = -80, segment.Spacing{Slice: 1.5, Row: 1.2, Column: 1.2}
	ph.pipes = []*pipe{
		{[]Vec{{caecumX, 0, 24}, {caecumX, 0, 80}}, caecumMm, caecumRim, airHu},
		{[]Vec{{caecumX, 0, -22}, {caecumX, 0, -21}}, 14, caecumRim, airHu},
	}
	in := ph.input()
	in.Bowel.Segments[1].Centreline = in.Bowel.Segments[1].Centreline[2:]
	out, err := Analyse(context.Background(), in, Options{})
	if err != nil || out.Caecum == nil {
		t.Fatal(err)
	}
	if z := out.Caecum.Lowest.Mm[2]; math.Abs(z+36) > 5 {
		t.Errorf("the lowest place lies at %v, not at -36", z)
	}
}

// Air in front of the body, a loop of small bowel with gas, a side branch and a band
// from the side of the caecum lie in the way.
func TestABusyLowerAbdomen(t *testing.T) {
	t.Parallel()
	ph := normal()
	mid := trunk.Along(course()[1], trunk.Minus(course()[2], course()[1]), 0.5)
	ph.pipes = append(ph.pipes,
		&pipe{[]Vec{{-35, 10, 30}, {-35, 30, 30}}, 11, 2, airHu},
		&pipe{[]Vec{mid, trunk.Along(mid, Vec{0, 1, 0}, 22)}, 0, 2.2, softHu},
		&pipe{[]Vec{trunk.Along(mid, Vec{1, 0, -1}, 6), trunk.Along(mid, Vec{1, 0, -1}, 14)}, 0, 2.2, softHu},
		&pipe{[]Vec{{caecumX - 18, -12, 5}, {caecumX - 18, 12, 5}, {caecumX - 38, 12, 5}, {caecumX - 38, -12, 5}, {caecumX - 18, -12, 5}}, 0, 2.5, softHu},
	)
	in := ph.input()
	air := in.Series.Reader.(*bodyphantom.Memory)
	for i := range air.Values {
		if row := i / air.Dims.Columns % air.Dims.Rows; row < 15 {
			air.Values[i] = airHu
		}
	}
	out, err := Analyse(context.Background(), in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != StatusFound && out.Status != StatusUncertain {
		t.Fatalf("status %s, reasons %v", out.Status, out.Reasons)
	}
	if out.Caecum.Lowest.Mm[2] < -30 || out.Caecum.ContentMl > 110 {
		t.Errorf("other gas belongs to the caecum: %+v", out.Caecum)
	}
}

func TestTheFirstFrontsAreTrimmed(t *testing.T) {
	t.Parallel()
	round := func(z float64) *front { return &front{centre: Vec{0, 0, z}, diameter: 5, long: 6} }
	wide := &front{centre: Vec{0, 0, 0}, diameter: 5, long: 40}
	c := &candidate{fronts: []*front{wide, round(1), round(20), round(22), round(24)}}
	if c.trim(); len(c.fronts) != 3 || c.fronts[0].centre[2] != 20 {
		t.Errorf("%d fronts are left", len(c.fronts))
	}
}

func TestInletNeedsNames(t *testing.T) {
	t.Parallel()
	if _, ok := (&Input{}).inletMm(); ok {
		t.Error("an inlet without a spine")
	}
}

func TestCompare(t *testing.T) {
	t.Parallel()
	value := func(mm float64) *Value {
		return new(measured.New(mm, 1, measured.Even("voxel size and slice thickness", 0.5)))
	}
	result := func(status string, mm float64) *Appendix {
		return &Appendix{
			Status: status, LengthMm: value(60), LargestDiameterMm: value(mm), Fat: Fat{DifferenceHu: value(4)}, SliceMm: 1, Options: Options{Factor: 1},
			DenseContent: []DenseContent{{Kind: KindAppendicolith}, {Kind: KindDense}},
		}
	}
	none := &Appendix{Status: StatusNotFound, SliceMm: 3, Options: Options{Factor: 1}}
	c := Compare(result(StatusFound, 6), result(StatusFound, 9))
	if c.Status != StatusBoth || !c.LargestDiameterMm.BeyondMeasurementError || c.LengthMm.BeyondMeasurementError || c.WallMm != nil || c.Appendicoliths != (CountChange{1, 1}) || len(c.Warnings) != 0 {
		t.Errorf("comparison %+v", c)
	}
	c = Compare(result(StatusUncertain, 6), result(StatusFound, 9))
	if c.LargestDiameterMm.BeyondMeasurementError || c.LargestDiameterMm.NotJudged == "" || len(c.Warnings) != 1 {
		t.Errorf("an uncertain tube is judged: %+v", c.LargestDiameterMm)
	}
	if c = Compare(result(StatusFound, 6), none); c.Status != StatusOnlyBefore || c.LargestDiameterMm != nil || len(c.Warnings) != 1 || c.Appendicoliths.After != 0 {
		t.Errorf("only before: %+v", c)
	}
	if Compare(none, result(StatusFound, 6)).Status != StatusOnlyAfter || Compare(none, none).Status != StatusNeither {
		t.Error("dates")
	}
}

// Fronts that lie too far apart, on average or at one place, are those of no tube.
func TestJumpsBetweenFronts(t *testing.T) {
	along := func(step, last float64) *candidate {
		c := &candidate{line: []Vec{{}}}
		for z := step; len(c.line) < 9; z += step {
			c.line = append(c.line, Vec{0, 0, z})
		}
		c.line = append(c.line, trunk.Along(c.line[8], Vec{0, 0, 1}, last))
		c.fronts, c.length = make([]*front, len(c.line)), length(c.line)
		return c
	}
	for _, k := range []struct {
		name       string
		step, last float64
		jumps      bool
	}{
		{"even fronts", layerMm, layerMm, false},
		{"all fronts far apart", 2 * layerMm, 2 * layerMm, true},
		{"one front far away", layerMm, 2 * longestStep * layerMm, true},
		{"one front just too far away", layerMm, 1.1 * longestStep * layerMm, true},
	} {
		if got := along(k.step, k.last).jumps(); got != k.jumps {
			t.Errorf("%s: %v", k.name, got)
		}
	}
}

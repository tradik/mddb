package spine

import (
	"context"
	"math"
	"slices"
	"testing"

	"mddb/internal/segment"
)

// wholeScan marks a test that analyses whole phantoms. Under the race detector
// one takes over a minute, and TestCombined runs the same goroutines.
func wholeScan(t *testing.T) {
	t.Helper()
	if raceEnabled {
		t.Skip("too slow under the race detector")
	}
}

// Several altered levels in one column, in coarse voxels.
func TestCombined(t *testing.T) {
	p := lumbar()
	p.find("L4").gas = 9
	p.find("L2").core = 80
	p.find("L1").frontLoss = 9.5
	p.find("L3").open = true
	s, err := Analyse(t.Context(), p.scan(prone, coarse), Options{Curves: []LevelRange{{From: 1, To: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(labels(s), []string{"T11", "T12", "L1", "L2", "L3", "L4", "L5"}) {
		t.Fatalf("labels %v", labels(s))
	}
	onlyMarks(t, s, "L4/L5 discGasMl", "L2 trabecularHu", "L1 wedgeRatio")
	if vertebraOf(t, s, "L3").CanalMm != nil {
		t.Error("a canal without a back wall is measured")
	}
	c, err := Compare(s, s, CompareOptions{})
	if err != nil || len(c.ChangesToReview) != 0 || len(c.Levels) != 7+2*8+1 {
		t.Fatalf("compared with itself: %+v, %v", c, err)
	}
	other := *s
	other.LabelsCertain = false
	if c, err = Compare(s, &other, CompareOptions{}); err != nil || c.MatchedBy != MatchedByShape {
		t.Errorf("matched by shape: %+v, %v", c, err)
	}
}

func TestFitPlane(t *testing.T) {
	want := plane{1, 0.2, -0.1}
	var points []point
	for u := -5.0; u <= 5; u++ {
		for v := -5.0; v <= 5; v++ {
			points = append(points, point{u, v, want.at(u, v)})
		}
	}
	points[7].h += 9 // an outgrowth
	got, spread, ok := fitPlane(points)
	if !ok || spread > 0.01 || math.Abs(got.a-1) > 0.01 || math.Abs(got.b-0.2) > 0.01 || math.Abs(got.c+0.1) > 0.01 {
		t.Errorf("%+v, spread %v, %v", got, spread, ok)
	}
	if _, _, ok := fitPlane(points[:2]); ok {
		t.Error("two points span a plane")
	}
	if _, _, ok := fitPlane(points[:9]); ok {
		t.Error("points on a line span a plane")
	}
}

func TestLines(t *testing.T) {
	values := []float64{1, 0, 0, 1, 1, 1, 0, 1}
	if first, end := longestAbove(values, 0.5, 0); first != 3 || end != 6 {
		t.Errorf("stretch %d to %d", first, end)
	}
	if first, end := longestAbove(values, 0.5, 1); first != 3 || end != 8 {
		t.Errorf("stretch with a gap %d to %d", first, end)
	}
	if first, end := longestAbove(values, 2, 1); first != end {
		t.Errorf("stretch without values %d to %d", first, end)
	}
	line := []Vec{{0, 0, 10}, {10, 0, 0}}
	for z, x := range map[float64]float64{12: 0, 5: 5, -3: 10} {
		if p := along(line, z); p[0] != x || p[2] != z {
			t.Errorf("at height %v: %v", z, p)
		}
	}
	if got := slope([]point{{u: 1, h: 2}, {u: 3, h: 6}}); got != 2 {
		t.Errorf("slope %v", got)
	}
	if got := slope(nil); got != 0 {
		t.Errorf("slope of nothing %v", got)
	}
	if bestPath(nil, nil) != nil || !math.IsNaN(median(nil)) {
		t.Error("something comes from nothing")
	}
	if gap := wallGap(make([]patch, 0), 180); gap != canalMin {
		t.Errorf("gap without a wall %v", gap)
	}
}

func TestExpected(t *testing.T) {
	none := math.NaN()
	for name, c := range map[string]struct {
		values []float64
		at     int
		want   float64
	}{
		"between two":       {[]float64{8, 1, 10}, 1, 9},
		"growing":           {[]float64{1, 6, 8}, 0, 4},
		"falling":           {[]float64{1, 6, 4}, 0, 6},
		"the last":          {[]float64{8, 6, 1}, 2, 4},
		"only one":          {[]float64{8, 1}, 1, 8},
		"beside an unknown": {[]float64{none, 1, 8}, 1, 8},
	} {
		if got := expected(c.values, c.at); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if !math.IsNaN(expected([]float64{none, 1, none}, 1)) {
		t.Error("a level without neighbours is compared")
	}
}

// Places without discs, and a column in which none stands out.
func TestNoDiscs(t *testing.T) {
	if got := chooseDiscs(make([]candidate, 100)); got != nil {
		t.Errorf("discs %v", got)
	}
	flat := &field{affine: affine{steps: [3]Vec{{0, 0, 1}, {0, 1, 0}, {1, 0, 0}}, inverse: [3]Vec{{0, 0, 1}, {0, 1, 0}, {1, 0, 0}}}}
	flat.box = segment.Box{Slices: segment.Range{End: 60}, Rows: segment.Range{End: 60}, Columns: segment.Range{End: 60}}
	flat.rows, flat.columns, flat.values = 60, 60, make([]int16, 60*60*60)
	middle := newFrame(Vec{30, 30, 30}, Vec{0, 0, 1}, Vec{0, -1, 0})
	lost := func() *disc { return &disc{frame: middle, depth: 30, width: 40} }
	d := lost()
	if flat.findPlates(d, 180); d.ok {
		t.Error("an even density has endplates")
	}
	d = lost()
	if flat.findPlates(d, 0); d.ok {
		t.Error("a disc as dense as bone has endplates")
	}
	// A thin plate of bone in the disc hides where the endplates begin.
	for i := range 60 * 60 {
		flat.values[30*60*60+i] = 500
	}
	d = lost()
	if flat.findPlates(d, 180); d.ok || d.above.found != 0 {
		t.Error("a disc full of bone has endplates")
	}
	clear(flat.values)
	l := &levels{discs: []*disc{lost(), {ok: true}, {ok: true}, lost(), lost()}, bodies: make([]*body, 4)}
	if l.trim(); len(l.discs) != 2 || len(l.bodies) != 1 {
		t.Errorf("%d discs and %d bodies are left", len(l.discs), len(l.bodies))
	}
	l = &levels{discs: []*disc{lost()}}
	if l.trim(); len(l.discs) != 0 || len(l.bodies) != 0 {
		t.Errorf("%d discs are left", len(l.discs))
	}

	// A body so flat that none of it lies away from the endplates.
	plate := func(h float64) *surface { return &surface{flat: plane{a: h}} }
	b := &body{frame: middle, top: plate(5), bottom: plate(-5), waist: ellipse(20, 15), depth: 30, width: 40}
	b.outlines, b.base = []outline{b.waist}, -5
	if !math.IsNaN(flat.trabecular(b)) {
		t.Error("the core of a flat body has a density")
	}
	if _, ok := flat.canalDepth(b, 180); ok {
		t.Error("a canal without an arch has a depth")
	}
	if !b.plausible() {
		t.Error("a flat body is refused")
	}
	if b.top = plate(-6); b.plausible() {
		t.Error("endplates in the wrong order make a body")
	}
}

func TestParallelEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := parallel(ctx, 3, func(int) { t.Error("work after the end") }); err == nil {
		t.Error("no error")
	}
}

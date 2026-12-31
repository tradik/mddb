package vessels

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp/trunk"
)

// bare is the work on an empty block of fat of 60 mm, for the parts that need no
// more.
func bare(t *testing.T) *work {
	t.Helper()
	return blockOf(t, func(Vec) float64 { return fatHu })
}

func blockOf(t *testing.T, value func(Vec) float64) *work {
	t.Helper()
	s := drawn(value, 0, Vec{}, Vec{59, 59, 59}, supine, cubes(1))
	g, err := trunk.NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	opts, _ := Options{}.resolve()
	w := &work{in: Input{Series: s}, opts: opts, geometry: g, soft: 50, noise: 5, smallest: 3, aorta: &aorta.Aorta{}, descent: []Vec{{30, 30, 59}, {30, 30, 40}}}
	w.lattice = latticeOf(g, Vec{}, Vec{59, 59, 59})
	if w.field, err = trunk.NewField(t.Context(), s, g, g.Box(Vec{}, Vec{59, 59, 59})); err != nil {
		t.Fatal(err)
	}
	if err := w.lattice.fill(t.Context(), w.field); err != nil {
		t.Fatal(err)
	}
	return w
}

// treeOf is a tree of straight courses with stations 2.5 mm apart.
func treeOf(w *work, courses ...[2]Vec) *tree {
	n := w.lattice.Count()
	t := &tree{work: w, system: Arterial, scale: scale{blood: 300, level: 150, calcium: 450, soft: 50}, set: make([]bool, n), blocked: make([]uint8, n), trunkSet: make([]bool, n), offset: 1}
	for _, line := range courses {
		c := course{parent: -1}
		along := unit(trunk.Minus(line[1], line[0]))
		u, v := axes(along)
		for d := 0.0; d <= distance(line[0], line[1]); d += stationMm {
			c.stations = append(c.stations, station{dist: d, section: section{at: trunk.Along(line[0], along, d), along: along, u: u, v: v, grid: 3, lumen: 300, clear: 1, equivalent: 6, longest: 6, shortest: 6}})
		}
		t.courses = append(t.courses, c)
	}
	return t
}

// TestLegWithoutBorder has a branch of the iliac artery that does not run to the
// back, so that it says nothing about where the common iliac artery ends.
func TestLegWithoutBorder(t *testing.T) {
	x := treeOf(bare(t), [2]Vec{{30, 30, 50}, {30, 30, 5}}, [2]Vec{{30, 30, 30}, {50, 30, 5}})
	x.courses[1].parent, x.courses[1].joint = 0, 8
	x.divide()
	x.nameLeg(0, left, iliacArteries)
	if s := x.segments[0]; s.name != NameCommonIliac+left || !strings.Contains(s.basis, "does not show") {
		t.Errorf("%s: %s", s.name, s.basis)
	}
}

// TestLongLeg has a vessel that is longer than a common iliac artery and does not
// divide.
func TestLongLeg(t *testing.T) {
	x := treeOf(bare(t), [2]Vec{{5, 5, 55}, {55, 55, 5}})
	x.divide()
	if x.nameLeg(0, right, iliacArteries); x.segments[0].name != NameIliac+right {
		t.Errorf("the name is %s", x.segments[0].name)
	}
	stations := x.courses[0].stations
	if x.farther(0, 500) != stations[len(stations)-1].at {
		t.Error("beyond the end there is another place")
	}
}

// TestFemoralBelowBranch cuts a segment below which a vessel branches off, and
// names one that begins below the head of the femur.
func TestFemoralBelowBranch(t *testing.T) {
	w := bare(t)
	x := treeOf(w, [2]Vec{{20, 30, 55}, {20, 30, 5}}, [2]Vec{{20, 30, 20}, {50, 30, 5}})
	x.courses[1].parent, x.courses[1].joint = 0, 14
	x.divide()
	lower := x.split(0, 6)
	for i := range x.segments {
		if s := x.segments[i]; i > 0 && i != lower && s.parent != lower+x.offset {
			t.Errorf("segment %d hangs on %d and not on the lower part %d", i, s.parent, lower+x.offset)
		}
	}
	// A ball of bone far below the end of the aorta and to its left.
	w.descent = []Vec{{0, 30, 190}, {0, 30, 180}}
	for i := range w.lattice.values {
		if distance(w.lattice.middle(i), Vec{52, 30, 30}) < 5 {
			w.lattice.values[i] = 400
		}
	}
	x.name(0, "taken", "")
	if x.first(0, NameCoeliac, ""); x.segments[0].name != "taken" {
		t.Error("a name was replaced")
	}
	if _, ok := w.femoralHead(left); ok {
		t.Error("a small piece of bone is taken for the head of a femur")
	}
}

func TestShortNames(t *testing.T) {
	both := map[string]bool{"liver": true, "spleen": true}
	if organWords(both) == organWords(map[string]bool{"liver": true}) || organWords(map[string]bool{"spleen": true}) != "the spleen" {
		t.Error("the organs have the wrong words")
	}
	if veinWords(true, true) == veinWords(true, false) || veinWords(false, true) != "a vein from below" {
		t.Error("the veins have the wrong words")
	}
}

func TestRegionsWithoutIliacs(t *testing.T) {
	w := bare(t)
	below := Vec{30, 30, 30}
	if w.regionOf(below) != RegionElsewhere {
		t.Error("without a bifurcation nothing is known below the aorta")
	}
	w.aorta.Bifurcation = &aorta.Bifurcation{Centre: Place{Mm: Vec{30, 30, 40}}}
	if w.regionOf(below) != RegionElsewhere {
		t.Error("without iliac arteries nothing is known below the aorta")
	}
	w.aorta.Bifurcation.LeftIliac = &aorta.Iliac{Centre: Place{Mm: Vec{32, 30, 30}}, EquivalentMm: 10}
	if w.regionOf(below) != RegionLeftIliac || w.regionOf(Vec{30, 30, 40 - iliacWayMm - 1}) != RegionElsewhere {
		t.Error("the way of the iliac artery is wrong")
	}
}

func TestSpotsAreCut(t *testing.T) {
	v := &Vessels{Calcium: Calcium{Spots: make([]Spot, maxSpots+3)}}
	v.Calcium.Spots[maxSpots+2].VolumeMm3 = 9
	if v.finishCalcium(); len(v.Calcium.Spots) != maxSpots || v.Calcium.Omitted != 3 || v.Calcium.Spots[0].VolumeMm3 != 9 {
		t.Errorf("%d spots, %d omitted", len(v.Calcium.Spots), v.Calcium.Omitted)
	}
}

// TestTooManyCourses has a forest that is full.
func TestTooManyCourses(t *testing.T) {
	w := bare(t)
	set := make([]bool, w.lattice.Count())
	var root int32
	for i := range set {
		if p := w.lattice.middle(i); distance(p, Vec{30, 30, p[2]}) < 3 {
			set[i], root = true, int32(i)
		}
	}
	f := newForest(w.lattice, set)
	f.paths = make([]path, maxCourses)
	if err := f.follow(t.Context(), []int32{root}, -1, 0, 0); err != nil || !f.truncated || len(f.paths) != maxCourses {
		t.Fatalf("%v, truncated %v", err, f.truncated)
	}
	v := &Vessels{Systems: []System{{System: Arterial, Coverage: Coverage{Truncated: true}}}}
	if w.warn(v); !strings.Contains(strings.Join(v.Warnings, " "), "more branches than are followed") {
		t.Errorf("warnings %v", v.Warnings)
	}
}

// TestStoppedContext ends the parts of a tree that are too short to be hit by
// chance.
func TestStoppedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w := bare(t)
	x := treeOf(w, [2]Vec{{30, 30, 50}, {30, 30, 30}})
	for i := range x.set {
		p := w.lattice.middle(i)
		x.set[i] = distance(p, Vec{30, 30, p[2]}) < 12 && p[2] < 24
		x.trunkSet[i] = p[2] >= 50
	}
	if err := x.separate(ctx, make([]bool, len(x.set))); err != nil {
		t.Errorf("nothing touches a trunk, and yet %v", err)
	}
	for i := range x.trunkSet {
		x.trunkSet[i] = w.lattice.middle(i)[2] < 4
	}
	if err := x.separate(ctx, make([]bool, len(x.set))); !errors.Is(err, context.Canceled) {
		t.Errorf("separate: %v", err)
	}
	for i := range x.set {
		p := w.lattice.middle(i)
		x.set[i] = distance(p, Vec{30, 30, p[2]}) < 12 && p[2] < 24
	}
	x.forest = newForest(w.lattice, x.set)
	if err := x.bridge(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("bridge: %v", err)
	}
}

// TestThinBehindGap has only a thread beyond the end of a wide vessel.
func TestThinBehindGap(t *testing.T) {
	w := bare(t)
	x := treeOf(w, [2]Vec{{30, 30, 55}, {30, 30, 35}})
	for i := range x.set {
		p := w.lattice.middle(i)
		x.set[i] = distance(p, Vec{30, 30, p[2]}) < 1 && p[2] < 28
	}
	x.forest = newForest(w.lattice, x.set)
	x.courses[0].stations[0].equivalent = 6
	if root, _ := x.ahead(&x.courses[0]); root >= 0 {
		t.Error("a thread is taken for the vessel that goes on")
	}
	if x.coverage(nil).SmallestMm != 0 {
		t.Error("a tree without segments has a smallest diameter")
	}
}

// TestMetalAtStop has metal at the end of a vessel, and calcium at a narrow place.
func TestMetalAtStop(t *testing.T) {
	x := treeOf(bare(t), [2]Vec{{30, 30, 57}, {30, 30, 5}})
	x.divide()
	c := &x.courses[0]
	c.end = EndStop
	if len(x.stopped(0)) != 1 {
		t.Error("a stop at full calibre is not marked")
	}
	c.stations[len(c.stations)-1].disturbed = DisturbedMetal
	if len(x.stopped(0)) != 0 {
		t.Error("a stop beside metal is marked")
	}
	narrow := &c.stations[10]
	x.work.smallest = 2
	narrow.equivalent, narrow.calcium.angles = 2.4, 0xfff
	if out, _ := x.narrowed(0); len(out) != 1 || !strings.Contains(strings.Join(out[0].Reasons, " "), "Calcium lies in the wall") {
		t.Errorf("narrowing with calcium: %+v", out)
	}
}

func TestUnclearVenaCava(t *testing.T) {
	w := bare(t)
	w.cava = &cavaTrack{hu: 60}
	s, _ := w.trunkOfCava(&VenaCava{Stations: []CavaStation{{BoundaryClear: true}, {}}})
	if s.Stations[0].Disturbed != "" || s.Stations[1].Disturbed != DisturbedEdge {
		t.Errorf("stations %+v", s.Stations)
	}
	if r := (&round{at: Vec{-500, 0, 0}}); w.trace(r, 30) {
		t.Error("an edge was found outside of the scan")
	}
	for i := range w.lattice.values {
		w.lattice.values[i] = 60
	}
	if r := (&round{at: Vec{3, 3, 30}}); w.trace(r, 30) {
		t.Error("the border of the scan is taken for an edge")
	}
}

func TestShortPath(t *testing.T) {
	x := treeOf(bare(t))
	x.forest = newForest(x.work.lattice, x.set)
	if c := x.courseOf(&path{cells: []int32{1, 2}, parent: -1}); !c.dead {
		t.Error("two cells make a course")
	}
}

// TestGrowStops ends the work on a vessel with a gap at every look at the context.
func TestGrowStops(t *testing.T) {
	w := blockOf(t, func(p Vec) float64 {
		if distance(p, Vec{30, 30, p[2]}) < 3 && (p[2] < 22 || p[2] > 32) {
			return 300
		}
		return fatHu
	})
	n := w.lattice.Count()
	p := &plan{system: Venous, blood: 300, level: 150, trunk: make([]bool, n), others: make([]bool, n)}
	for i := range p.trunk {
		p.trunk[i] = w.lattice.middle(i)[2] >= 50
	}
	all := &countdown{Context: context.Background()}
	all.left.Store(1 << 40)
	x, err := w.grow(all, p)
	if err != nil || len(x.courses) != 2 || x.courses[1].gap == 0 {
		t.Fatalf("%v, courses %+v", err, x)
	}
	for left := range 1<<40 - all.left.Load() {
		ctx := &countdown{Context: context.Background()}
		ctx.left.Store(left)
		if _, err := w.grow(ctx, p); !errors.Is(err, context.Canceled) {
			t.Fatalf("after %d looks: %v", left, err)
		}
	}
}

// TestLegFromHead has a head of the femur above the first station of a vessel.
func TestLegFromHead(t *testing.T) {
	w := blockOf(t, func(p Vec) float64 {
		if distance(p, Vec{30, 30, 34}) < 20 {
			return 300
		}
		return fatHu
	})
	w.descent = []Vec{{-40, 30, 190}, {-40, 30, 180}}
	x := treeOf(w, [2]Vec{{30, 5, 25}, {30, 5, 4}})
	x.divide()
	if x.femoral(0, left, iliacArteries); x.segments[0].name != NameCommonFemoral+left {
		t.Errorf("the name is %q", x.segments[0].name)
	}
}

// TestLeave has the density of a wide vessel step to another one, for a part of the
// way, little by little, and in a vessel that is too thin to tell.
func TestLeave(t *testing.T) {
	x := treeOf(bare(t), [2]Vec{{30, 30, 57}, {30, 30, 5}})
	for name, v := range map[string]struct {
		lumen func(i int) float64
		mm    float64
		kept  int
	}{
		"step":   {func(i int) float64 { return 300 - 100*float64(min(1, i/12)) }, 6, 12},
		"part":   {func(i int) float64 { return 300 - 200*float64(min(1, i/12)-min(1, i/16)) }, 6, 21},
		"slowly": {func(i int) float64 { return 300 - 7*float64(i) }, 6, 21},
		"thin":   {func(i int) float64 { return 300 - 100*float64(min(1, i/12)) }, 3, 21},
		"other":  {func(int) float64 { return 180 }, 6, 0},
	} {
		c := x.courses[0]
		c.stations = append([]station(nil), c.stations...)
		for i := range c.stations {
			c.stations[i].lumen, c.stations[i].equivalent = v.lumen(i), v.mm
		}
		if c.leave(&x.scale, 4.5); len(c.stations) != v.kept || c.dead != (v.kept < 3) {
			t.Errorf("%s: %d stations are left, not %d", name, len(c.stations), v.kept)
		}
	}
}

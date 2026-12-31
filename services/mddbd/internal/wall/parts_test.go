package wall

import (
	"errors"
	"math"
	"testing"
)

// spot is one place of the sheet.
func spot(s *sheet, x, z int) []int32 {
	return []int32{int32(s.at(x, z))} //nolint:gosec // G115: a sheet has fewer places
}

func TestLocations(t *testing.T) {
	a := ready(t, plain())
	z := a.sheet.grid.NZ / 2
	if got, side := a.location(arcRays, z, false); got != LocationMidline || side != "" {
		t.Errorf("got %s %s", got, side)
	}
	a.navel.x, a.navel.z, a.navel.found = arcRays, z, true
	if got, _ := a.location(arcRays+28, z, false); got != LocationUmbilicus {
		t.Errorf("beside the umbilicus: %s", got)
	}
	if got, side := a.location(arcRays-60, z, false); got != LocationLateral || side != SideRight {
		t.Errorf("to the side: %s %s", got, side)
	}
}

func TestMaskStaysOnTheSheet(t *testing.T) {
	a := ready(t, with(fatHernia()))
	s := a.sheet
	places := spot(s, arcRays, s.grid.NZ/2)
	p := &protrusion{window: s.window(places, 10)}
	p.region = make([]bool, p.grid.Count())
	for x := arcRays - 4; x <= arcRays+4; x++ {
		for depth := 3; depth < 9; depth++ {
			p.region[p.index(x, depth, s.grid.NZ/2)] = true
		}
	}
	// The corners enclose the whole body, with its back and what lies above.
	mask, box := p.mask(shape{low: Vec{-300, -300, 0}, high: Vec{300, 300, 400}})
	if mask.Count() == 0 || mask.Count() > 60 || box.Slices.End-box.Slices.Start > 2 {
		t.Errorf("%d voxels in %+v", mask.Count(), box)
	}
	if !p.covers(arcRays, s.grid.NZ/2) || p.covers(arcRays+40, s.grid.NZ/2) {
		t.Error("the place of the protrusion is wrong")
	}
	if empty := (&protrusion{window: p.window, region: make([]bool, p.grid.Count())}).measure(a.tones, 1); empty.ml != 0 || empty.length != 0 {
		t.Errorf("nothing measures %+v", empty)
	}
	// Without a wall beside it, the usual thickness is taken.
	if got := s.thicknessAround(nil, 0); got != 0 {
		t.Errorf("no surroundings are %v thick", got)
	}
	if s.reachesCavity(s.sized(places), 0, a.tones.at(layerPart)) == s.reachesCavity(s.sized(spot(s, arcRays+120, 5)), 0, a.tones.at(layerPart)) {
		t.Error("the opening and the closed wall look the same")
	}
}

func TestNothingToMeasure(t *testing.T) {
	a := ready(t, plain())
	s := a.sheet
	for i := range s.skipped {
		s.skipped[i] = skipCut
	}
	if got := s.subcutaneous(); got != 0 {
		t.Errorf("fat of %v mm", got)
	}
	if _, ok := s.widthAt(3, a.tones.at(layerPart)); ok {
		t.Error("a hidden midline has a width")
	}
	// Widths that show only here and there give no largest one.
	for z := range s.grid.NZ {
		for x := range across {
			if z%8 == 0 {
				s.skipped[s.at(x, z)] = skipNothing
			}
		}
	}
	a.measureMidline()
	if m := a.wall.Midline; m.Widest != nil || !m.Assessable {
		t.Errorf("midline %+v", m)
	}
}

func TestDrawnBetween(t *testing.T) {
	for name, c := range map[string]struct {
		values []float64
		seen   []bool
		closed bool
		want   []float64
		ok     bool
	}{
		"nothing seen": {[]float64{1, 2}, []bool{false, false}, true, []float64{1, 2}, false},
		"one seen":     {[]float64{0, 7, 0}, []bool{false, true, false}, true, []float64{7, 7, 7}, true},
		"open line":    {[]float64{0, 2, 0, 4, 0}, []bool{false, true, false, true, false}, false, []float64{2, 2, 3, 4, 4}, true},
		"closed line":  {[]float64{0, 2, 0, 4, 0, 0}, []bool{false, true, false, true, false, false}, true, []float64{2.5, 2, 3, 4, 3.5, 3}, true},
	} {
		t.Run(name, func(t *testing.T) {
			if ok := drawnBetween(c.values, c.seen, c.closed); ok != c.ok {
				t.Errorf("got %v", ok)
			}
			for i, want := range c.want {
				if math.Abs(c.values[i]-want) > 1e-9 {
					t.Fatalf("got %v, want %v", c.values, c.want)
				}
			}
		})
	}
}

func TestCourseWithoutRadii(t *testing.T) {
	var radii, skin circle
	for ray := range skin {
		skin[ray] = 120
	}
	if got := fitted(&radii, &skin); got != skin {
		t.Error("without radii the course is not that of the skin")
	}
}

func TestPlanesWithoutTheTrunk(t *testing.T) {
	a := ready(t, plain())
	s := a.sheet
	n := a.Grid.NZ
	// The upper planes, and one in the middle, show no trunk in one part.
	for z := range n {
		if z == n/2 || z > n-4 {
			a.base.valid[z] = false
		}
	}
	for z := range s.grid.NZ {
		s.course(z)
	}
	s.skip(a.lung, a.bone)
	missing := 0
	for _, why := range s.skipped {
		if why == skipNoBody {
			missing++
		}
	}
	if missing < across || missing > len(s.skipped)/3 {
		t.Errorf("%d places have no trunk", missing)
	}
}

func TestLayerWithoutFat(t *testing.T) {
	a := ready(t, plain())
	s := a.sheet
	for i := range s.hu {
		s.hu[i] = drawnMuscle
	}
	clear(s.seen)
	if err := s.findEdge(t.Context(), a.tones); err != nil {
		t.Fatal(err)
	}
	for i := range s.seen {
		if s.seen[i] {
			t.Fatal("the layer shows without fat over it")
		}
	}
}

func TestCourseFarOffIsTheUsualOne(t *testing.T) {
	a := ready(t, plain())
	rest, usual := make([]circle, a.Grid.NZ), make([]circle, a.Grid.NZ)
	for z := range rest {
		for ray := range rays {
			rest[z][ray] = 60
		}
	}
	if got := a.base.bridged(rest, usual, a.Grid.NZ/2); got != usual[0] {
		t.Error("values far off were taken")
	}
}

func TestUnclearPlacesAreListedOnce(t *testing.T) {
	a := ready(t, plain())
	at := func(x, z int, size float64) opening {
		return opening{places: spot(a.sheet, x, z), width: size, length: size}
	}
	for _, o := range []opening{at(arcRays, 30, 10), at(arcRays+4, 30, 20), at(arcRays, 31, 5), at(arcRays+90, 30, 12)} {
		a.unclear(o, unclearSoft)
	}
	if u := a.wall.UnclearPlaces; len(u) != 2 || u[0].WidthMm != 20 || u[1].WidthMm != 12 {
		t.Errorf("got %+v", u)
	}
}

func TestSliceIsLostWhileTheWallIsRead(t *testing.T) {
	p := plain()
	a := ready(t, p)
	s := p.scan(supine, usual, wide)
	s.Reader.(*memory).failAt = 10
	if err := a.prepare(t.Context(), s); !errors.Is(err, errRead) {
		t.Errorf("got %v", err)
	}
}

package aorta

import (
	"errors"
	"math"
	"strings"
	"testing"

	"mddb/internal/segment"
	"mddb/internal/spine"
)

// labelled is a column with a vertebra every 27 mm, L4 beside the bifurcation.
func labelled() *spine.Spine {
	s := &spine.Spine{LabelsCertain: true}
	for i, name := range []string{"", "T12", "L1", "L2", "L3", "L4", "Lx"} {
		v := spine.Vertebra{Label: name}
		v.Centre.Mm[2] = 185 - 27*float64(i)
		s.Vertebrae = append(s.Vertebrae, v)
	}
	return s
}

func TestNamedLevels(t *testing.T) {
	if namedLevels(nil) != nil || namedLevels(&spine.Spine{Vertebrae: labelled().Vertebrae}) != nil {
		t.Error("uncertain names are used")
	}
	z := zones{levels: namedLevels(labelled()), arch: 1}
	if len(z.levels) != 5 {
		t.Fatalf("%d vertebrae are named", len(z.levels))
	}
	for _, c := range []struct {
		i      int
		height float64
		zone   Zone
		name   string
	}{
		{0, 300, ZoneArch, ""}, {1, 165, ZoneThoracic, "T12"}, {1, 150, ZoneAboveRenal, "T12"}, {1, 131, ZoneAboveRenal, "L1"},
		{1, 104, ZoneBelowRenal, "L2"}, {1, 50, ZoneBelowRenal, "L4"}, {1, 10, ZoneBelowRenal, ""},
	} {
		if zone, name := z.of(c.i, c.height); zone != c.zone || name != c.name {
			t.Errorf("at %.0f mm lies %s %q, want %s %q", c.height, zone, name, c.zone, c.name)
		}
	}
}

func TestEstimatedZones(t *testing.T) {
	z := zones{lungEnd: math.Inf(1), renalBelow: math.Inf(-1), basis: BasisNone, arch: 1}
	for i, want := range []Zone{ZoneArch, ZoneUnknown} {
		if got, _ := z.of(i, 100); got != want {
			t.Errorf("without a landmark the zone is %s, want %s", got, want)
		}
	}
	at := section{frame: frame{origin: vec{0, 0, -50}}}
	if (&survey{n: [3]int{1, 1, 1}, cell: [3]float64{1, 1, 1}}).lungBeside(&at) {
		t.Error("lung lies outside the scan")
	}
}

func TestReasonsForNoScore(t *testing.T) {
	good := Series{SliceDirection: Vec{0, 0, 1}, SliceThicknessMm: 1.5, Spacing: segment.Spacing{Slice: 1.5}}
	quiet := &tube{score: 100, noise: 10}
	if score, reason := quiet.scoreOf(good, false); score == nil || *score != 50 || reason != "" {
		t.Errorf("the score is %v, %s", score, reason)
	}
	leaning, unknown, thick, apart := good, good, good, good
	leaning.SliceDirection, unknown.SliceThicknessMm, thick.SliceThicknessMm, apart.Spacing.Slice = Vec{0, 1, 0}, 0, 5, 4
	for want, c := range map[string]struct {
		tube     *tube
		series   Series
		contrast bool
	}{
		"contrast agent": {quiet, good, true}, "across the patient": {quiet, leaning, false}, "not known": {quiet, unknown, false},
		"thicker or farther": {quiet, thick, false}, "farther apart": {quiet, apart, false}, "noise": {&tube{noise: 40}, good, false},
	} {
		if score, reason := c.tube.scoreOf(c.series, c.contrast); score != nil || !strings.Contains(reason, want) {
			t.Errorf("%s: the score is %v, %s", want, score, reason)
		}
	}
}

// drawnAnalysis is one whose vessel is a given number of cross-sections in the
// middle of a scan of 200 mm.
func drawnAnalysis(sections int) *analysis {
	a := &analysis{vessel: &vessel{contrast: true}, tube: &tube{}, survey: &survey{}}
	a.affine = affine{steps: [3]vec{{0, 0, 1}, {0, 1, 0}, {1, 0, 0}}}
	a.series.Dims = segment.Dims{Slices: 200, Rows: 20, Columns: 20}
	for i := range sections {
		a.vessel.sections = append(a.vessel.sections, section{frame: frame{origin: vec{0, 0, 120 - sectionMm*float64(i)}}, whole: true})
	}
	return a
}

func TestWarnings(t *testing.T) {
	a := drawnAnalysis(10)
	out := &Aorta{Contrast: true, ZonesCertain: true, SliceMm: 1}
	a.tube.noise = noiseWarning + 1
	text := strings.Join(a.warnings(out), " ")
	for _, want := range []string{"noisy", "up to the upper end", "down to the lower end"} {
		if !strings.Contains(text, want) {
			t.Errorf("no word of %q in %q", want, text)
		}
	}
	a.split = &split{}
	if text = strings.Join(a.warnings(out), " "); !strings.Contains(text, "where the diameter falls") || strings.Contains(text, "lower end") {
		t.Errorf("a bifurcation that is not certain gives %q", text)
	}
}

func TestUsable(t *testing.T) {
	var refusal *Refusal
	for sections, reason := range map[int]string{4: ReasonNotInView, 40: ReasonUnclear} { // no edge shows in them
		if err := drawnAnalysis(sections).usable(); !errors.As(err, &refusal) || refusal.Reason != reason {
			t.Errorf("%d cross-sections give %v", sections, err)
		}
	}
}

func TestTooLittleToGoBy(t *testing.T) {
	line := make([]node, 5)
	if got := (&field{}).upstream(line, 50); len(got) != len(line) {
		t.Error("a short line is followed")
	}
	s := &Summary{}
	if s.taper([]*Station{{}, {}}, 1); s.TaperMmPer100Mm != 0 {
		t.Error("two stations have a taper")
	}
}

// roundSection is a cross-section with an outline of a radius, of which a part shows.
func roundSection(radius float64, shows bool) section {
	s := section{whole: true}
	for i := range rays {
		if s.radii[i] = radius; shows {
			s.edge[i] = 1
		}
	}
	s.shape = s.outline.shape()
	return s
}

func TestTrim(t *testing.T) {
	v := &vessel{}
	for _, shows := range []bool{false, true, true, false} {
		v.sections = append(v.sections, roundSection(11, shows))
	}
	if v.trim(); len(v.sections) != 2 {
		t.Errorf("%d cross-sections are left", len(v.sections))
	}
	v.straighten(nil, vec{}) // too short: nothing is measured again
	if v.sections[1].shape != roundSection(11, true).shape {
		t.Error("a short vessel is changed")
	}
}

func TestExpectedRadius(t *testing.T) {
	v := &vessel{sections: []section{roundSection(10, true), roundSection(12, false), roundSection(25, false), roundSection(10, true)}}
	line := v.expect(make([]node, 4))
	for i, want := range []float64{10, 10, 25, 10} { // a wide part stays wide
		near(t, "radius to expect", line[i].prior, want, 0.1)
	}
}

func TestZonesFromLungsAlone(t *testing.T) {
	a := drawnAnalysis(3)
	a.survey = &survey{n: [3]int{40, 40, 60}, cell: [3]float64{2.5, 2.5, 2.5}, origin: vec{-50, -50, 0}}
	a.survey.values = make([]int16, 40*40*60)
	for i := range a.survey.values {
		a.survey.values[i] = -850
	}
	for i := range a.vessel.sections {
		a.vessel.sections[i].along = vec{0, 0, -1}
	}
	if z := a.findZones(); z.basis != BasisLungs || z.lungEnd != 115 {
		t.Errorf("zones come from %s down to %.0f", z.basis, z.lungEnd)
	}
	clear(a.survey.values)
	a.split = &split{origin: vec{0, 0, 60}}
	if z := a.findZones(); z.basis != BasisBifurcation || z.renalBelow != 60+infrarenalMm {
		t.Errorf("zones come from %s, %.0f mm", z.basis, z.renalBelow)
	}
}

func TestBridge(t *testing.T) {
	line := []node{{}, {prior: 10, trusted: true}, {}, {prior: 12, trusted: true}, {}}
	bridge(line)
	for i, want := range []float64{10, 10, 11, 12, 12} {
		near(t, "radius", line[i].prior, want, 0)
	}
}

func TestBetweenWithoutAWholeSection(t *testing.T) {
	v := &vessel{sections: make([]section, 3)}
	if k := v.between(vec{0, 0, 10}, 0, 20); k != -1 {
		t.Errorf("section %d is taken", k)
	}
}

func TestGridBorder(t *testing.T) {
	g := &grid{n: 5, values: make([]float64, 25)}
	if !g.atBorder([]int{12, 10}) || g.atBorder([]int{12}) {
		t.Error("the border of the grid is somewhere else")
	}
	if g.onLine(1, 0, 1) {
		t.Error("a line without both of its sides")
	}
}

func TestNothingUpstream(t *testing.T) {
	fat := drawn(func(vec) float64 { return fatValue }, 5, vec{-40, -40, 0}, vec{40, 40, 80}, supine, segment.Spacing{Slice: 2, Row: 2, Column: 2})
	line := resampled([]node{{vec{0, 0, 60}, 11, true}, {vec{0, 0, 10}, 11, true}})
	if got := whole(t, fat).upstream(line, 50); len(got) != len(line) || got[0] != line[0] {
		t.Errorf("in fat the line goes on to %v", got[0].at)
	}
}

func TestLayerWithoutBlood(t *testing.T) {
	v := &vessel{soft: 50}
	if got := v.layerOn(make([]float64, 30), 11, 300); got != 11 {
		t.Errorf("the layer is %.1f mm thick, want all of the radius", got)
	}
}

func TestRayAtTheBorder(t *testing.T) {
	s := &survey{n: [3]int{10, 10, 1}, cell: [3]float64{2, 2, 2}, values: make([]int16, 100)}
	ray := func(x, y float64, d [2]float64) float64 { return s.ray(s.values, x, y, d, 0, band{-50, 50}, 30) }
	near(t, "way to the left border", ray(10, 10, [2]float64{1, 0}), 7, 0)
	near(t, "way to the back border", ray(10, 10, [2]float64{0, -1}), 10, 0)
	near(t, "way outside", ray(-4, 10, [2]float64{1, 0}), 0, 0)
	if d := s.ray(s.values, 10, 10, directions[0], 0, band{-50, 50}, 5); !math.IsNaN(d) {
		t.Errorf("an edge at %.1f mm in an even plane", d)
	}
}

func TestNoiseOutsideTheField(t *testing.T) {
	v, f := tubeWith(t, 1, 5, segment.Spacing{Slice: 2, Row: 2, Column: 2})
	v.sections[0].origin = vec{500, 0, 0}
	near(t, "noise", v.noise(f), 5, 1.5)
}

func TestOneStationIsNotMarked(t *testing.T) {
	a := drawnAnalysis(1)
	a.opts.MinChannelMm2 = DefaultMinChannelMm2
	stations := make([]Station, 3)
	stations[1].SecondChannel = &Channel{AreaMm2: 90}
	for _, m := range a.marks() {
		if m.kind == KindChannel && a.along(stations, m) != nil {
			t.Error("a channel in a single cross-section is marked")
		}
	}
}

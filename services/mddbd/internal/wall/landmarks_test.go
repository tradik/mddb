package wall

import (
	"math"
	"slices"
	"testing"
)

// upper is a trunk with the lower chest, an umbilicus at L4 and a sternum. The
// tip of the xiphoid process is at T11.
func upper() *phantom {
	return &phantom{low: 60, high: 330, fat: 25, noise: 10, between: 12, navel: 98, lungFrom: 250, sternum: 262, sternumTop: 325}
}

func failed(checks []Check) []string {
	var out []string
	for _, c := range checks {
		if !c.Passed {
			out = append(out, c.Name)
		}
	}
	return out
}

func TestLandmarksShow(t *testing.T) {
	p := upper()
	p.parted = []parted{{170, 220, 30}}
	w := analysed(t, p)
	u, x := w.Umbilicus, w.Xiphoid
	if u == nil || !u.Certain || u.Confidence != 1 || math.Abs(u.Centre.Mm[2]-p.navel) > 5 || w.UmbilicusReason != "" {
		t.Fatalf("umbilicus %+v %q", u, w.UmbilicusReason)
	}
	if x == nil || !x.Certain || x.Confidence != 1 || math.Abs(x.Tip.Mm[2]-p.sternum) > xiphoidErrorMm || math.Abs(x.Tip.Mm[0]) > 4 || w.XiphoidReason != "" {
		t.Fatalf("xiphoid %+v %q", x, w.XiphoidReason)
	}

	l := w.Midline.WidestLocation
	if l == nil || l.Level != "L1" || l.LevelUnknown != "" || l.NearCostalMargin || l.CostalMarginMm != nil {
		t.Fatalf("location %+v", l)
	}
	if s := w.Midline.WidestAt.Voxel.Slice; math.Abs(float64(l.Slice)-s) > 0.5 || l.ZMm != w.Midline.WidestAt.Mm[2] {
		t.Errorf("slice %d of %v", l.Slice, s)
	}
	if l.ZMm < 170 || l.ZMm > 220 {
		t.Errorf("widest at %v", l.ZMm)
	}
	// Positive towards the head.
	for name, c := range map[string]struct {
		d    LandmarkDistance
		want float64
	}{"umbilicus": {l.FromUmbilicusMm, l.ZMm - p.navel}, "xiphoid": {l.FromXiphoidMm, l.ZMm - p.sternum}} {
		if c.d.Value == nil || !c.d.Certain || c.d.Reason != "" || math.Abs(*c.d.Value-c.want) > c.d.Uncertainty.PlusMinus {
			t.Errorf("%s: %+v, want %v", name, c.d, c.want)
		}
	}
	if *l.FromUmbilicusMm.Value < 0 || *l.FromXiphoidMm.Value > 0 {
		t.Error("the signs are wrong")
	}
}

func TestDoubtfulLandmarks(t *testing.T) {
	p := upper()
	p.navel, p.secondNavel, p.broadTip, p.between = 160, 240, true, 25
	w := analysed(t, p)
	if u := w.Umbilicus; u == nil || u.Certain || u.Confidence >= 1 || !slices.Equal(failed(u.Checks), []string{checkOnlyOne, checkLevel}) {
		t.Errorf("umbilicus %+v", u)
	}
	x := w.Xiphoid
	if x == nil || x.Certain || !slices.Contains(failed(x.Checks), checkNarrows) {
		t.Fatalf("xiphoid %+v", x)
	}
	m := w.Midline
	if m.WidestLocation.FromUmbilicusMm.Certain || m.WidestLocation.FromXiphoidMm.Certain {
		t.Errorf("certain from doubtful landmarks: %+v", m.WidestLocation)
	}
	for _, s := range m.StandardPlaces {
		if s.Certain {
			t.Errorf("certain from a doubtful umbilicus: %+v", s)
		}
	}
	said := 0
	for _, text := range w.Warnings {
		if text == "The umbilicus is doubtful, and so are the names and distances taken from it." || text == "The lower end of the sternum is doubtful, and so are the distances from it." {
			said++
		}
	}
	if said != 2 {
		t.Errorf("warnings %q", w.Warnings)
	}
}

func TestLandmarksMissing(t *testing.T) {
	// An abdomen without the chest and above the usual height of the umbilicus.
	high := plain()
	high.low, high.high = 150, 240
	w := analysed(t, high)
	if w.Umbilicus != nil || w.UmbilicusReason != reasonNavelBelow || w.Xiphoid != nil || w.XiphoidReason != reasonNoChest {
		t.Errorf("%+v %q, %+v %q", w.Umbilicus, w.UmbilicusReason, w.Xiphoid, w.XiphoidReason)
	}
	l := w.Midline.WidestLocation
	if d := l.FromUmbilicusMm; d.Value != nil || d.Certain || d.Reason != reasonNavelBelow {
		t.Errorf("from the umbilicus %+v", d)
	}
	if d := l.FromXiphoidMm; d.Value != nil || d.Certain || d.Reason != reasonNoChest {
		t.Errorf("from the xiphoid %+v", d)
	}
	for _, s := range w.Midline.StandardPlaces {
		if s.ZMm != nil || s.WidthMm != nil || s.Certain || s.Reason != reasonNavelBelow {
			t.Errorf("standard place %+v", s)
		}
	}
	if w := analysed(t, plain()); w.UmbilicusReason != reasonNoNavel {
		t.Errorf("reason %q", w.UmbilicusReason)
	}
}

func TestSternumWithoutEnd(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*analysis)
		want   string
	}{
		"no sternum": {func(a *analysis) { draw(a, 0, 30) }, reasonNoSternum},
		// It leaves the scan at its lower end.
		"no end": {func(a *analysis) { draw(a, 2*sternumOver, 8) }, reasonSternumEnd},
	} {
		// The planes are shared by all copies of the analysis.
		a := ready(t, upper())
		planes := *a.Planes
		planes.Values = slices.Clone(planes.Values)
		a.Planes = &planes
		c.change(a)
		a.xiphoid()
		if a.wall.Xiphoid != nil || a.wall.XiphoidReason != c.want {
			t.Errorf("%s: %+v %q", name, a.wall.Xiphoid, a.wall.XiphoidReason)
		}
	}
}

// draw gives the front of every plane, as deep as the sternum and up to a width
// from the middle, one value over that of muscle.
func draw(a *analysis, over int16, wide float64) {
	for z := range a.Grid.NZ {
		layer := a.LayerOf(z)
		for i := range layer {
			x, y := a.Cell(i)
			deep := y - a.base.centre[z][1] + a.base.outer[z][0]
			if math.Abs(x-a.base.centre[z][0]) < wide && deep > -2 && deep < 12 {
				layer[i] = int16(a.tones.muscle) + over
			}
		}
	}
}

func TestLevelOrReason(t *testing.T) {
	p := plain()
	a := ready(t, p)
	if _, why := a.levelOrReason(160); why != levelNoSpine {
		t.Error(why)
	}
	a.opts.Spine = p.column()
	if _, why := a.levelOrReason(160); why != levelNone {
		t.Error(why)
	}
	a.wall.Levels = []Level{{"L2", 165}}
	if name, why := a.levelOrReason(160); name != "L2" || why != "" {
		t.Error(name, why)
	}
	a.wall.Levels = nil
	a.opts.Spine.LabelsCertain = false
	if _, why := a.levelOrReason(160); why != levelUncertain {
		t.Error(why)
	}
}

func TestSternumWithGaps(t *testing.T) {
	a := ready(t, upper())
	planes := *a.Planes
	planes.Values = slices.Clone(planes.Values)
	a.Planes = &planes
	base := *a.base
	base.valid = slices.Clone(base.valid)
	a.base = &base
	parts, _ := a.followSternum(chest(a.Planes, a.lung))
	tip := parts[len(parts)-1].z
	// A plane without bone or without a trunk in one part does not end the sternum.
	layer := a.LayerOf(parts[2].z)
	for i := range layer {
		layer[i] = min(layer[i], 50)
	}
	base.valid[parts[4].z] = false
	again, open := a.followSternum(chest(a.Planes, a.lung))
	if open || len(again) != len(parts)-2 || again[len(again)-1].z != tip {
		t.Errorf("%d planes to %d, want %d to %d", len(again), again[len(again)-1].z, len(parts)-2, tip)
	}
}

// The abdomen of a patient on the front rolls to one side and is pressed flat.
func TestUmbilicusOnTheFront(t *testing.T) {
	p := upper()
	p.aside = 24
	stated := ""
	lying := func(way [3]Vec) *Umbilicus {
		t.Helper()
		w, err := Analyse(t.Context(), p.scan(way, usual, wide), Options{Spine: p.column(), PatientPosition: stated})
		if err != nil || w.Umbilicus == nil {
			t.Fatalf("%+v %v", w, err)
		}
		if at := w.Umbilicus.Centre.Mm; math.Abs(at[0]-p.aside) > besideMiddle || math.Abs(at[2]-p.navel) > 5 {
			t.Errorf("at %v", at)
		}
		return w.Umbilicus
	}
	if u := lying(prone); !u.Certain || u.Reason != "" {
		t.Errorf("beside the middle of the body: %+v", u)
	}
	p.fat, p.navelFat = 22, 17
	if u := lying(prone); u.Certain || u.Reason != reasonFlatNavel || !slices.Equal(failed(u.Checks), []string{checkStandsOut}) {
		t.Errorf("flat: %+v", u)
	}
	if u := lying(supine); u.Certain || u.Reason != "" {
		t.Errorf("flat on the back: %+v", u)
	}
	// What is stated counts more than which way up the pictures are.
	for position, want := range map[string]string{"HFP": reasonFlatNavel, "FFS": "", "HFDL": ""} {
		stated = position
		if u := lying(supine); u.Reason != want {
			t.Errorf("%s: %+v", position, u)
		}
	}
	if u := lying(prone); u.Certain || (u.Reason != "") != (stated == "HFP") {
		t.Errorf("stated %s: %+v", stated, u)
	}
}

func TestRectusMiddleFallsBack(t *testing.T) {
	a := ready(t, upper())
	a.tones.muscle, a.tones.fat = 2000, 1000 // no muscle shows
	if got := a.rectusMiddle(10); got != arcRays {
		t.Errorf("middle %v", got)
	}
}

// Bone behind the sternum, like a heart with contrast agent, is left out.
func TestSternumIsNoDeepBone(t *testing.T) {
	a := ready(t, upper())
	planes := *a.Planes
	planes.Values = slices.Clone(planes.Values)
	a.Planes = &planes
	z := a.Grid.NZ - 1
	for !a.base.valid[z] {
		z--
	}
	layer, centre := a.LayerOf(z), a.base.centre[z]
	for i := range layer {
		if x, y := a.Cell(i); math.Abs(x-centre[0]) < 10 && y > centre[1]-a.base.outer[z][0]+2*sternumDeep && y < centre[1] {
			layer[i] = 1000
		} else {
			layer[i] = 0
		}
	}
	if p, ok := a.sternumAt(z, centre[0]); ok {
		t.Errorf("%+v", p)
	}
}

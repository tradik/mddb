package entheses

import (
	"context"
	"math"
	"testing"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
	"mddb/internal/wall"
)

// block is a scene of one value.
func block(t *testing.T, hu int16) *scene {
	t.Helper()
	s := normal().scan()
	g, err := trunk.NewGeometry(s)
	if err != nil {
		t.Fatal(err)
	}
	view, err := closeup.New(context.Background(), s, g, Vec{-40, -40, -40}, Vec{40, 40, 40}, coarse)
	if err != nil {
		t.Fatal(err)
	}
	for i := range view.Hu {
		view.Hu[i] = hu
	}
	out := &scene{View: view, mm: coarse, out: 1, side: 1, pelvis: &wall.Pelvis{Middle: -60, FatHu: fatHu}, soft: muscleHu, noise: 5, denseHu: 200}
	out.split()
	return out
}

func TestAViewWithoutBone(t *testing.T) {
	s := block(t, muscleHu)
	if m := s.muscle(0); m.Reason != reasonNoMuscle {
		t.Errorf("muscle without bone: %+v", m)
	}
	if m := s.muscle(100); m.Reason != reasonNoLevel {
		t.Errorf("muscle above the view: %+v", m)
	}
	f := &Focus{Focus: closeup.Focus{Cells: []int32{5}}}
	if s.gap(f, muscleHu); f.SeparateConfidence != 1 || f.GapHu != nil {
		t.Errorf("gap without bone: %+v", f)
	}
	if hu, gas := block(t, 500).around([]int32{4000}); hu != muscleHu || gas {
		t.Errorf("a focus in dense surroundings: %v %v", hu, gas)
	}
}

func TestBoneWithoutMuscle(t *testing.T) {
	s := block(t, fatHu)
	for i := range s.Hu {
		if p := s.Place(i); math.Abs(p[1]) < 5 && p[0] > 0 {
			s.Hu[i] = boneHu
		}
	}
	s.split()
	if m := s.muscle(0); m.Reason != reasonNoMuscle {
		t.Errorf("muscle in fat: %+v", m)
	}
}

func TestTheTendonNeedsTheLesserTrochanter(t *testing.T) {
	if mm := toTendon(nil, Vec{}); mm <= besideTendonMm {
		t.Errorf("%v mm from a tendon that was not found", mm)
	}
	if d := between(new(measured.New(0, 1)), new(measured.New(0, 1)), 1, 1); d.Percent != 0 {
		t.Errorf("percent of nothing: %+v", d)
	}
}

func TestCompare(t *testing.T) {
	value := func(v float64) Value { return measured.New(v, 1, measured.Even("voxel size and slice thickness", 1)) }
	focus := func(site string, at Vec, mm float64) Focus {
		return Focus{Focus: closeup.Focus{DiametersMm: [3]Value{value(mm)}, VolumeMm3: value(mm * mm)}, Site: site, Side: SideRight, FromHeadMm: at}
	}
	result := func(area float64, foci ...Focus) *Entheses {
		return &Entheses{
			Foci: foci, SliceMm: 1, ThresholdHu: 180, Options: Options{Factor: 1}, Iliopsoas: Iliopsoas{Right: Muscle{AreaCm2: new(value(area))}},
			Sites: []Site{{Name: SiteIliacCrest, Side: SideRight, Assessed: true}, {Name: SiteIschium, Side: SideRight}},
		}
	}
	before := result(20, focus(SiteIliacCrest, Vec{0, 0, 100}, 5), focus(SiteIliacCrest, Vec{0, 40, 100}, 5), focus(SiteIschium, Vec{0, 40, -50}, 5))
	after := result(15, focus(SiteIliacCrest, Vec{4, 0, 104}, 12), focus(SiteIliacCrest, Vec{0, -40, 100}, 5))
	c := Compare(before, after)
	want := []string{StatusBoth, StatusOnlyBefore, StatusNotComparable, StatusOnlyAfter}
	if len(c.Foci) != len(want) {
		t.Fatalf("%d foci", len(c.Foci))
	}
	for i, status := range want {
		if c.Foci[i].Status != status {
			t.Errorf("focus %d: %s, want %s", i, c.Foci[i].Status, status)
		}
	}
	if f := c.Foci[0]; *f.Before != 0 || *f.After != 0 || !f.LongestMm.BeyondMeasurementError || f.VolumeMm3 == nil {
		t.Errorf("matched focus %+v", f)
	}
	if c.Iliopsoas.RightAreaCm2 == nil || !c.Iliopsoas.RightAreaCm2.BeyondMeasurementError || c.Iliopsoas.LeftAreaCm2 != nil || len(c.Warnings) != 0 {
		t.Errorf("comparison %+v", c)
	}
	after.SliceMm, after.ThresholdHu = 3, 350
	if c = Compare(before, after); len(c.Warnings) != 2 {
		t.Errorf("warnings %v", c.Warnings)
	}
}

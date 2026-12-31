package bowel

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
)

func TestNormal(t *testing.T) {
	b := normalOnce(t)
	wantNoPlaces(t, b)
	ph := normal()
	colon, small, rectum := one(t, b, ClassLarge), one(t, b, ClassSmall), one(t, b, ClassRectum)
	wantValue(t, "volume of the colon", colon.VolumeMl, lumenMl(ph.tubes[0]), 25)
	wantValue(t, "volume of the small bowel", small.VolumeMl, lumenMl(ph.tubes[3]), 3)
	wantValue(t, "largest calibre of the colon", *colon.MaxCalibreMm, 2*1.2*colonRadius, 2)
	wantValue(t, "calibre of the small bowel", *small.MedianCalibreMm, 2*smallRadius, 1)
	wantValue(t, "wall of the stomach", *one(t, b, ClassStomach).Wall.ThicknessMm, 4, 0.7)
	wantValue(t, "fat around the colon", *colon.FatHu, -100, 5)
	wantValue(t, "fat elsewhere", *b.Fat.ReferenceHu, -100, 5)
	if colon.LengthMm.Value < 400 || colon.LengthMm.Value > 520 {
		t.Errorf("the colon is %v mm long", colon.LengthMm.Value)
	}
	for i, s := range colon.Centreline[1:] {
		if step := s.AlongMm - colon.Centreline[i].AlongMm; math.Abs(step-sectionMm) > 1.5 {
			t.Fatalf("stations %d are %.1f mm apart", i, step)
		}
		if d, _ := ph.tubes[0].near(s.Place.Mm); s.WholeLumen && d > 6 {
			t.Errorf("station %d lies %.1f mm beside the middle line", i, d)
		}
	}
	if colon.CaecumRegion != true || rectum.Class != ClassRectum || len(b.Levels) != 1 || b.Levels[0].Class != ClassStomach {
		t.Errorf("caecum %v, levels %+v", colon.CaecumRegion, b.Levels)
	}
	if b.GravityBasis != GravityByPosition || b.Divide.Basis != DivideByVertebrae || len(b.Landmarks) != 3 || len(b.Limits) < 5 {
		t.Errorf("basis %s %s, landmarks %v", b.GravityBasis, b.Divide.Basis, b.Landmarks)
	}
	if v := b.Coverage.TracedShare; v.Value <= 0.4 || v.Value >= 1 || v.Uncertainty.High < v.Value {
		t.Errorf("coverage %+v", v)
	}
	sum := 0.0
	for _, r := range b.Regions[4:] {
		sum += r.GasMl.Value
	}
	if math.Abs(sum-b.Contents.GasMl.Value) > 0.5 || b.Regions[0].Region != RegionUpper {
		t.Errorf("the quadrants hold %.1f of %.1f ml", sum, b.Contents.GasMl.Value)
	}
	text, err := json.Marshal(b)
	if err != nil || strings.Contains(string(text), "null,\"quadrant\"") {
		t.Error(err)
	}
	for _, key := range []string{`"placesToReview":[]`, `"gasOutsideBowel":[]`, `"stomaLike":[]`, `"tracedShare"`} {
		if !strings.Contains(string(text), key) {
			t.Errorf("no %s in the JSON", key)
		}
	}
}

func TestWideLoopLevelsAndGasOutside(t *testing.T) {
	b := blockedOnce(t)
	if k := kindsOf(b); len(b.PlacesToReview) != 5 || k[KindWideCalibre] != 1 || k[KindCalibre] != 1 || k[KindLevels] != 1 || k[KindOutsideGas] != 2 {
		t.Errorf("places %v", k)
	}
	wide := placeOf(t, b, KindWideCalibre, "")
	wantValue(t, "calibre", wide.Measurements[MeasureCalibre], 2*wideRadius, 1.5)
	if wide.ComparedWith.Value != DefaultSmallBowelCalibreMm || wide.Class != ClassSmall || wide.Confidence < 0.8 {
		t.Errorf("wide loop: %+v", wide)
	}
	change := placeOf(t, b, KindCalibre, "")
	wantValue(t, "wider side", change.Measurements[MeasureWide], 2*wideRadius, 1.5)
	wantValue(t, "narrower side", change.Measurements[MeasureNarrow], 2*narrowRadius, 1.5)
	wantValue(t, "ratio", change.Measurements[MeasureRatio], wideRadius/narrowRadius, 0.3)
	if d := distance(change.Centre.Mm, at(-58+65, -30, -12)); d > 15 {
		t.Errorf("the calibre changes %.0f mm from the drawn place", d)
	}
	levels := placeOf(t, b, KindLevels, "")
	wantValue(t, "levels", levels.Measurements[MeasureCount], 3, 0)
	front := placeOf(t, b, KindOutsideGas, LocationWall)
	wantValue(t, "gas under the wall", front.Measurements[MeasureVolume], pocketMl, 2)
	behind := placeOf(t, b, KindOutsideGas, LocationRetroperitoneal)
	wantValue(t, "gas behind the cavity", behind.Measurements[MeasureVolume], behindMl, 0.4)
	if behind.Quadrant != QuadrantLowerLeft || distance(behind.Centre.Mm, at(70, 66, -30)) > 4 {
		t.Errorf("gas behind the cavity: %+v", behind.Centre)
	}
}

func TestPouchesWallAndFat(t *testing.T) {
	b := pouchedOnce(t)
	if k := kindsOf(b); len(b.PlacesToReview) != 4 || k[KindOutsideGas] != 1 || k[KindOutpouchings] != 1 || k[KindWall] != 1 || k[KindFat] != 1 {
		t.Errorf("places %v", k)
	}
	pouches := placeOf(t, b, KindOutpouchings, "")
	wantValue(t, "outpouchings", pouches.Measurements[MeasureCount], pouchCount, 0)
	if len(pouches.Reasons) != 2 || pouches.Class != ClassLarge || pouches.Quadrant != QuadrantLowerLeft {
		t.Errorf("outpouchings: %+v", pouches)
	}
	dense := 0
	for _, p := range b.Outpouchings {
		wantValue(t, "size of an outpouching", p.SizeMm, 2*pouchRadius, 3.5)
		if p.DenseContent {
			dense++
		}
	}
	if dense != 1 {
		t.Errorf("%d outpouchings with dense content", dense)
	}
	wantValue(t, "thick wall", placeOf(t, b, KindWall, "").Measurements[MeasureWall], thickWall, 0.7)
	fat := placeOf(t, b, KindFat, "")
	wantValue(t, "fat", fat.Measurements[MeasureFatRise], raisedHu+100, 5)
	if fat.Quadrant != QuadrantLowerRight {
		t.Errorf("denser fat %s", fat.Quadrant)
	}
	placeOf(t, b, KindOutsideGas, LocationBowelWall)
	wantValue(t, "wall of the colon", *one(t, b, ClassLarge).Wall.ThicknessMm, colonWall, 0.7)
}

// Levels are across gravity, whichever way the patient lies.
func TestPositions(t *testing.T) {
	for name, c := range map[string]struct {
		ph       *phantom
		position string
		down     Vec
		basis    string
	}{
		"prone":            {normal().lie(bodyphantom.Prone, at(0, 1, 0), -18), "HFP", at(0, -1, 0), GravityByPosition},
		"left side down":   {normal().lie(bodyphantom.LeftDown, at(-1, 0, 0), -29), "HFDL", at(1, 0, 0), GravityByPosition},
		"right side down":  {normal().lie(bodyphantom.RightDown, at(1, 0, 0), 29), "HFDR", at(-1, 0, 0), GravityByPosition},
		"position missing": {normal().lie(bodyphantom.LeftDown, at(-1, 0, 0), -29), "", at(1, 0, 0), GravityByPictures},
	} {
		t.Run(name, func(t *testing.T) {
			b := mustAnalyse(t, coarse(c.ph), c.position)
			wantNoPlaces(t, b)
			if b.Gravity != c.down || b.GravityBasis != c.basis {
				t.Errorf("gravity %v by %s", b.Gravity, b.GravityBasis)
			}
			if len(b.Levels) != 1 || b.Levels[0].Class != ClassStomach || b.Levels[0].FluidMl.Value < 10 {
				t.Fatalf("levels %+v", b.Levels)
			}
			if off := math.Abs(-b.Levels[0].Centre.Mm[0]*c.down[0] - b.Levels[0].Centre.Mm[1]*c.down[1] - c.ph.tubes[1].level); off > 2.5 {
				t.Errorf("the level lies %.1f mm beside the drawn one", off)
			}
			said := strings.Contains(strings.Join(b.Warnings, " "), "position of the patient is not stated")
			if said != (c.basis != GravityByPosition) {
				t.Errorf("warnings %v", b.Warnings)
			}
		})
	}
}

func TestContrastInBowel(t *testing.T) {
	ph := coarse(normal())
	ph.tubes[4].fluidHu = 1200
	ph.tubes[3].fluidHu, ph.tubes[3].level = 400, 42 // half full
	b := mustAnalyse(t, ph, "HFS")
	wantNoPlaces(t, b)
	wantValue(t, "contrast agent", b.Contents.ContrastMl, lumenMl(ph.tubes[4])+lumenMl(ph.tubes[3])/2, 12)
	if n := len(classed(b, ClassSmall)); n != 2 {
		t.Errorf("%d segments of small bowel, want the one with gas and the one with contrast agent", n)
	}
	if !strings.Contains(strings.Join(b.Warnings, " "), "causes streaks") {
		t.Errorf("warnings %v", b.Warnings)
	}
}

func TestCollapsed(t *testing.T) {
	ph := coarse(normal())
	for _, one := range ph.tubes {
		one.radius, one.level = even(2), math.Inf(1)
	}
	b := mustAnalyse(t, ph, "HFS")
	wantNoPlaces(t, b)
	if len(b.Segments) != 0 || b.Coverage.TracedShare.Value != 0 || !strings.Contains(strings.Join(b.Warnings, " "), "Little of the bowel") {
		t.Errorf("%d segments, coverage %+v, warnings %v", len(b.Segments), b.Coverage, b.Warnings)
	}
	if n := b.GasMask().Count(); n != 0 {
		t.Errorf("%d voxels of gas", n)
	}
}

func TestMasks(t *testing.T) {
	b := pouchedOnce(t)
	voxelMl := 1.6 * 1.6 * 1.6 / 1000
	near := func(name string, ml, want float64) {
		if math.Abs(ml-want) > 0.05*want+0.05 {
			t.Errorf("the mask of %s holds %.2f ml, want %.2f", name, ml, want)
		}
	}
	near("gas", float64(b.GasMask().Count())*voxelMl, b.Contents.GasMl.Value)
	near("gas outside", float64(b.OutsideGasMask().Count())*voxelMl, b.GasOutsideBowelMl.Value)
	sum := 0.0
	for _, p := range b.Outpouchings {
		sum += p.VolumeMl.Value
	}
	near("outpouchings", float64(b.OutpouchingMask().Count())*voxelMl, sum)
	for _, s := range b.Segments {
		near(s.Class, float64(b.SegmentMask(s.ID).Count())*voxelMl, s.VolumeMl.Value)
	}
	if b.SegmentMask(0) != nil || b.SegmentMask(len(b.Segments)+1) != nil {
		t.Error("a mask of a segment that does not exist")
	}
}

package bowel

import (
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
)

// straight is a loop with gas between two places.
func straight(from, to Vec, radius float64) *tube {
	return &tube{line: []Vec{from, to}, radius: even(radius), wall: 2.5, level: math.Inf(-1)}
}

// Gas that lies in a layer without a wall is named by its place, a round pocket is
// not said to lie outside bowel.
func TestGasOutsideBowelByPlace(t *testing.T) {
	ph := coarse(normal())
	ph.tubes = ph.tubes[:3]
	ph.over = []ball{
		ballAt(-12, 24, 93, 17, 17, 4.5, airHu), ballAt(-72, -55, 70, 20, 6, 8, airHu), ballAt(0, -40, -12, 18, 4, 18, airHu),
		ballAt(-40, -30, -60, 12, 12, 12, airHu), ballAt(45, -40, -60, 12, 3.6, 9, airHu),
	}
	b, err := ph.analysed("HFS", Options{MinOutsideGasMl: 2.5})
	if err != nil {
		t.Fatal(err)
	}
	places := map[string]int{}
	for _, g := range b.GasOutsideBowel {
		places[g.Location]++
	}
	if len(b.GasOutsideBowel) != 4 || places[LocationDiaphragm] != 1 || places[LocationLiver] != 1 || places[LocationBetween] != 2 {
		t.Errorf("gas outside bowel %v", places)
	}
	if n := kindsOf(b)[KindOutsideGas]; n != 3 {
		t.Errorf("%d places, want those of 2.5 ml or more", n)
	}
	if len(b.GasUnclear) != 1 || b.GasUnclear[0].Location != "" || distance(b.GasUnclear[0].Centre.Mm, at(-40, -30, -60)) > 4 {
		t.Errorf("unclear %+v", b.GasUnclear)
	}
}

// stoolPhantom has stool in the ascending colon.
func stoolPhantom() *phantom {
	ph := normal()
	colon := ph.tubes[0]
	colon.level, colon.fluidHu = math.Inf(1), 45
	for z := -58.0; z <= 4; z += 7.5 {
		for x := -117.0; x <= -91; x += 7.5 {
			for y := -13.0; y <= 13; y += 7.5 {
				if z > -34 && z < -20 && math.Abs(x+104) < 6 && math.Abs(y) < 6 {
					continue // a lump
				}
				ph.over = append(ph.over, ballAt(x, y, z, 2.7, 2.7, 2.7, airHu))
			}
		}
	}
	return ph
}

// Bubbles close together are stool, with the lumps between them.
func TestStool(t *testing.T) {
	ph := stoolPhantom()
	colon := ph.tubes[0]
	b := mustAnalyse(t, ph, "HFS")
	wantNoPlaces(t, b)
	part := &tube{line: colon.line[:2], radius: colon.radius}
	if v := b.Contents.StoolMl.Value + b.Contents.GasMl.Value - lumenMl(ph.tubes[1:4]...); v < 0.2*lumenMl(part) || v > 1.2*lumenMl(part) {
		t.Errorf("%.0f ml of stool and bubbles, drawn in %.0f ml", v, lumenMl(part))
	}
	large := classed(b, ClassLarge)
	if len(large) == 0 || large[0].Quadrant != QuadrantLowerRight || b.OutpouchingsAssessed > 0.3 {
		t.Errorf("large bowel %+v, assessed %v", len(large), b.OutpouchingsAssessed)
	}
}

// Neighbouring ends of two segments are compared, whichever is wider, and a small
// step is not marked.
func TestFacingSegments(t *testing.T) {
	ph := normal()
	ph.voxel.Slice, ph.voxel.Row, ph.voxel.Column = 2.4, 2.4, 2.4
	ph.tubes = append(ph.tubes[:3],
		straight(at(-64, -30, 2), at(-14, -30, 2), 18), straight(at(22, -30, 2), at(70, -30, 2), 7.5),
		straight(at(-64, -34, -78), at(-18, -34, -78), 7.5), straight(at(12, -34, -68), at(64, -34, -68), 18),
		straight(at(-64, -34, -34), at(-14, -34, -34), 18), straight(at(24, -34, -34), at(70, -34, -34), 12),
	)
	// Dense content near the vertebrae may lie in a vessel, and a level in a narrow
	// loop is none of the wide ones.
	ph.over = []ball{ballAt(0, 18, 10, 8, 8, 30, 350)}
	b, err := ph.analysed("HFS", Options{LargeBowelCalibreMm: 30, SmallBowelCalibreMm: 30})
	if err != nil {
		t.Fatal(err)
	}
	if n := kindsOf(b)[KindCalibre]; n != 2 {
		t.Errorf("%d changes of calibre, want 2: %v", n, kindsOf(b))
	}
	for _, p := range b.PlacesToReview {
		if p.Kind == KindCalibre {
			wantValue(t, "ratio", p.Measurements[MeasureRatio], 18/7.5, 0.5)
			if p.Checks[0].Name != "sameLumen" || p.Checks[0].Passed {
				t.Errorf("checks %+v", p.Checks)
			}
		}
	}
	if b.Contents.ContrastMl.Value != 0 {
		t.Errorf("%v ml of contrast agent in bowel", b.Contents.ContrastMl.Value)
	}
}

// Many levels in even loops of small bowel are counted, those in narrow ones not.
func TestLevelsInSmallBowel(t *testing.T) {
	ph := coarse(normal()).lie(bodyphantom.Supine, at(0, -1, 0), 10)
	ph.tubes = ph.tubes[:3]
	for _, z := range []float64{8, -22, -52} {
		ph.tubes = append(ph.tubes, &tube{line: []Vec{at(-52, -30, z), at(52, -30, z)}, radius: even(11), wall: 2, level: 30})
	}
	ph.tubes = append(ph.tubes, &tube{line: []Vec{at(-10, -30, -78), at(4, -30, -78)}, radius: even(9), wall: 2, level: 30})
	b := mustAnalyse(t, ph, "HFS")
	p := placeOf(t, b, KindLevels, "")
	wantValue(t, "levels", p.Measurements[MeasureCount], 3, 1)
	if len(b.Levels) < 4 || p.Checks[2].Name != "inSmallBowelLike" {
		t.Errorf("%d levels, checks %+v", len(b.Levels), p.Checks)
	}
}

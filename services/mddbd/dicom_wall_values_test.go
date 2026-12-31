package main

import (
	"context"
	"testing"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bowel"
	"mddb/internal/segment"
	"mddb/internal/stats"
	"mddb/internal/vessels"
	"mddb/internal/wall"
)

// Results of the wall and of the bowel in which every field has a value, which no
// drawing of a reasonable size gives.

func placeAt(z float64) wall.Place {
	return wall.Place{Voxel: segment.Point{Slice: z / 3, Row: 20.4, Column: 30.6}, Mm: wall.Vec{10, -60, z}}
}

func wallValue(value float64, unit string, off float64) wall.Value {
	return wall.Value{Value: value, Unit: unit, Uncertainty: &stats.Uncertainty{PlusMinus: off, Basis: []stats.Term{{Source: "method", PlusMinus: off}}}}
}

// fullWall is larger at the later date.
func fullWall(later bool) *wall.Wall {
	more, share := 0.0, 0.875
	if later {
		more = 12
	}
	place := func(kind, location, side, level string, clock, z float64, values map[string]wall.Value) wall.PlaceToReview {
		return wall.PlaceToReview{
			Kind: kind, Location: location, Side: side, Level: level, Clock: clock, Centre: placeAt(z), Measurements: values,
			Contents: &wall.Contents{Fat: 1}, Reasons: []string{"It is open."}, Confidence: 0.6, Checks: []wall.Check{{Name: "a", Passed: true}},
		}
	}
	w := &wall.Wall{
		PlacesToReview: []wall.PlaceToReview{
			place(wall.KindWallOpening, wall.LocationUmbilicus, "", "L4", 12, 90, map[string]wall.Value{
				wall.MeasureOpeningWidth: wallValue(15+more, "mm", 2), wall.MeasureVolume: wallValue(4+more, "ml", 1),
			}),
			place(wall.KindGroin, wall.LocationGroin, wall.SideLeft, "", 0, 0, map[string]wall.Value{wall.MeasureCalibre: wallValue(28, "mm", 3)}),
		},
		UnclearPlaces: []wall.UnclearPlace{{Reason: "unclear"}}, StomaLike: []wall.Place{placeAt(80)}, ContourSliceReason: "partly", Umbilicus: &wall.Umbilicus{Centre: placeAt(88), Certain: true, Reason: "partly", Confidence: 1, Checks: []wall.Check{{Name: "a", Passed: true}}},
		UmbilicusReason: "partly", XiphoidReason: "partly", Xiphoid: &wall.Xiphoid{Tip: placeAt(190), Confidence: 0.75, Checks: []wall.Check{{Name: "a"}}},
		Midline: fullMidline(20+more, !later), Options: wall.Options{MidlineReferenceMm: wall.DefaultMidlineReferenceMm},
		Groin: wall.Groin{
			Assessable: true, Reason: "partly", Left: &wall.GroinSide{CalibreMm: new(wallValue(28, "mm", 3)), Reason: "partly"}, Right: rightGroin(later),
			AsymmetryMl: new(wallValue(11, "ml", 3)),
		},
		Hiatus:        wall.Hiatus{Assessable: true, Reason: "partly", AboveMm: new(wallValue(5, "mm", 4)), WidthMm: new(wallValue(18, "mm", 4))},
		AssessedShare: share, NotAssessed: []wall.Arc{{FromClock: 1.9, ToClock: 12.99, FromZMm: 10, ToZMm: 60, Reason: "the body reaches beyond the scanned field"}},
		Levels: []wall.Level{{Label: "L4", ZMm: 74}}, SubcutaneousMm: 20, SliceMm: 1, Warnings: []string{"a warning"}, Limits: []string{"An empty list does not mean that there is no hernia."},
	}
	// The last place is a part of the midline, on both dates.
	part := place(wall.KindSeparation, wall.LocationAboveUmbilicus, "", "L3", 12, 100, map[string]wall.Value{
		wall.MeasureSeparation: wallValue(26+more, "mm", 3), wall.MeasureSeparationLength: wallValue(40+more, "mm", 6),
	})
	part.Contents, part.Segment = nil, &fullMidline(26+more, true).AboveReference[0]
	w.PlacesToReview = append(w.PlacesToReview, part)
	if later {
		w.PlacesToReview[1] = place(wall.KindHiatus, wall.LocationHiatus, "", "T11", 0, 300, map[string]wall.Value{wall.MeasureAboveDiaphragm: wallValue(30, "mm", 4)})
		w.SliceMm = 3
	} else {
		w.Xiphoid = nil // and the reason instead
	}
	return w
}

func bowelValue(value, off float64) measured.Value {
	return measured.Value{Value: value, Uncertainty: measured.Interval{Low: value - off, High: value + off/2, Sources: []measured.Source{{Basis: "voxel size", Minus: off, Plus: off / 2}}}}
}

// fullBowel holds more outpouchings at the later date.
func fullBowel(later bool) *bowel.Bowel {
	more := 0.0
	if later {
		more = 9
	}
	change := func(z float64) bowel.PlaceToReview {
		return bowel.PlaceToReview{
			Kind: bowel.KindCalibre, Segment: 1, Class: bowel.ClassLarge, Quadrant: bowel.QuadrantLowerLeft, Centre: placeAt(z),
			Measurements: map[string]measured.Value{bowel.MeasureRatio: bowelValue(2.5+more, 0.2), bowel.MeasureWide: bowelValue(50, 2)},
			ComparedWith: bowel.Mark{Measurement: bowel.MeasureRatio, Value: 2, Basis: "a common starting point"},
			Reasons:      []string{"The calibre changes abruptly."}, Confidence: 0.5, Checks: []bowel.Check{{Name: "a"}},
		}
	}
	levels := []bowel.Level{{Quadrant: bowel.QuadrantLowerLeft}}
	b := &bowel.Bowel{
		PlacesToReview: []bowel.PlaceToReview{change(90)},
		Contents:       bowel.Contents{GasMl: bowelValue(100+10*more, 5), FluidMl: bowelValue(20, 2), DenseMl: bowelValue(30, 4), StoolMl: bowelValue(20, 4), ContrastMl: bowelValue(10, 4)},
		Segments:       []bowel.Segment{{ID: 1, Class: bowel.ClassLarge}},
		Widest:         []bowel.Widest{{Class: bowel.ClassLarge, Segment: 1, CalibreMm: bowelValue(50+more, 2), Place: placeAt(90), Quadrant: bowel.QuadrantLowerLeft}},
		Levels:         levels, GasOutsideBowelMl: bowelValue(0.5, 0.1), GasUnclear: []bowel.GasPocket{{}},
		PouchesByArea:        []bowel.PouchesCount{{Quadrant: bowel.QuadrantUpperLeft, Count: bowelValue(0, 0)}, {Quadrant: bowel.QuadrantLowerLeft, Count: bowelValue(4+more, 1)}},
		OutpouchingsAssessed: 0.9, Coverage: bowel.Coverage{TracedMl: 60, BowelLikeMl: 100, TracedShare: bowelValue(0.6, 0.1), Statement: "Only this part was followed."},
		StomaLike: []bowel.Place{placeAt(80)}, Landmarks: []bowel.Landmark{{Label: "L4", Mm: bowel.Vec{0, 0, 74}}}, Gravity: bowel.Vec{0, 1, 0},
		GravityBasis: bowel.GravityByPosition, SliceMm: 1, FromZMm: 0, ToZMm: 300, Warnings: []string{"a warning"}, Limits: []string{"Inflammation is not assessed."},
		Options: bowel.Options{Factor: 1},
	}
	if later {
		b.PlacesToReview = append(b.PlacesToReview, change(250), bowel.PlaceToReview{
			Kind: bowel.KindOutsideGas, Quadrant: bowel.QuadrantUpperLeft, Location: bowel.LocationWall, Centre: placeAt(200),
			Measurements: map[string]measured.Value{bowel.MeasureVolume: bowelValue(3, 1)}, ComparedWith: bowel.Mark{Measurement: bowel.MeasureVolume, Value: 0.1, Unit: "ml"}, Confidence: 0.7, Reasons: []string{"No wall shows."},
		})
		b.Widest = append(b.Widest, bowel.Widest{Class: bowel.ClassSmall, CalibreMm: bowelValue(20, 2), Quadrant: bowel.QuadrantUpperLeft})
		b.Gravity = bowel.Vec{0, -1, 0} // levels are not compared
	}
	return b
}

// fullResults lets the analyses answer with these, the later ones for the series
// with more columns.
func fullResults(t *testing.T, columns int) (undo func()) {
	t.Helper()
	wallBefore, bowelBefore, vesselsBefore := analyseWall, analyseBowel, analyseVessels
	analyseWall = func(_ context.Context, s wall.Series, _ wall.Options) (*wall.Wall, error) {
		return fullWall(s.Dims.Columns > columns), nil
	}
	analyseBowel = func(_ context.Context, in bowel.Input, _ bowel.Options) (*bowel.Bowel, error) {
		return fullBowel(in.Series.Dims.Columns > columns), nil
	}
	analyseVessels = func(_ context.Context, in vessels.Input, o vessels.Options) (*vessels.Vessels, error) {
		if o.MaxSliceMm == plainVessels {
			return vesselsWithout(50), nil
		}
		return fullVessels(in.Series.Dims.Columns > columns), nil
	}
	undoTissue := fullTissue(columns)
	return func() {
		undoTissue()
		analyseWall, analyseBowel, analyseVessels = wallBefore, bowelBefore, vesselsBefore
	}
}

// rightGroin holds nothing at the earlier date.
func rightGroin(later bool) *wall.GroinSide {
	if later {
		return &wall.GroinSide{CalibreMm: new(wallValue(9, "mm", 3)), AreaCm2: new(0.6)}
	}
	return &wall.GroinSide{Reason: "no structure was found"}
}

package main

import (
	"slices"
	"testing"

	"mddb/internal/stats"
	"mddb/internal/wall"
)

// A distance between the rectus muscles says where it was measured.
func TestReportMidlineSaysWhere(t *testing.T) {
	of := func(plusMinus float64) *stats.Uncertainty {
		return stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: plusMinus})
	}
	w := &wall.Wall{Options: wall.Options{MidlineReferenceMm: 20}}
	if midlineNotes(w) != nil {
		t.Error("notes about a midline that was not measured")
	}
	w.Midline = wall.Midline{Assessable: true, Widest: &wall.Value{Value: 30, Unit: "mm", Uncertainty: of(3)}}
	if got := midlineNotes(w); !slices.Equal(got, []string{
		"Largest distance between the rectus muscles: 30 mm +/- 3, level not determined.", "Rectus muscles nowhere more than 20 mm apart over 10 mm of height or more where they were measured.",
	}) {
		t.Errorf("%q", got)
	}
	w.Midline.WidestLocation = &wall.MidlineLocation{LevelUnknown: "the vertebral column was not measured", FromXiphoidMm: wall.LandmarkDistance{Reason: "x"}}
	if got := midlineWidest(&w.Midline); got != "Largest distance between the rectus muscles: 30 mm +/- 3, level not determined (the vertebral column was not measured), "+
		"distance from the umbilicus not determined, distance from the xiphoid process not determined." {
		t.Errorf("%q", got)
	}
	w.Midline.WidestLocation = &wall.MidlineLocation{
		Level: "L1", NearCostalMargin: true, FromUmbilicusMm: wall.LandmarkDistance{Value: new(84.0), Uncertainty: of(5), Certain: true}, FromXiphoidMm: wall.LandmarkDistance{Value: new(-42.0)},
	}
	w.Midline.AboveReference = []wall.MidlineSegment{
		{TopLevel: "T12", BottomLevel: "L2", LengthMm: wall.Value{Value: 60, Uncertainty: of(4)}, WidestMm: 31, BeyondMeasurementError: true}, {LengthMm: wall.Value{Value: 25}, WidestMm: 22, AtLeast: true},
	}
	w.Midline.StandardPlaces = []wall.StandardPlace{
		{Place: wall.PlaceAboveUmbilicus, FromUmbilicusMm: 30, Level: "L3", WidthMm: &wall.Value{Value: 18, Uncertainty: of(3)}, Certain: true},
		{Place: wall.PlaceAtUmbilicus, WidthMm: &wall.Value{Value: 0, Uncertainty: of(3)}},
		{Place: wall.PlaceBelowUmbilicus, FromUmbilicusMm: -20, Reason: "it lies outside the heights that were looked at"},
	}
	want := []string{
		"Largest distance between the rectus muscles: 30 mm +/- 3, at L1, 8.4 cm +/- 0.5 above the umbilicus, 4.2 cm below the xiphoid process, whose place is doubtful." +
			" A rib lies next to it, so the width can be that of the angle of the ribs.",
		"Rectus muscles more than 20 mm apart over 6 cm +/- 0.4 of height, from T12 to L2, at most 31 mm.",
		"Rectus muscles more than 20 mm apart over at least 2.5 cm of height, levels not determined, at most 22 mm, which is not above it by more than the measurement error.",
		"Distance between the rectus muscles 3 cm above the umbilicus: 18 mm +/- 3, at L3.",
		"Distance between the rectus muscles at the umbilicus: up to 3 mm, but the place of the umbilicus is doubtful.",
		"Distance between the rectus muscles 2 cm below the umbilicus: not measured, it lies outside the heights that were looked at.",
	}
	if got := midlineNotes(w); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	text := &reportText{}
	at := newReportDate(revFirst, revSecond)
	wallAtDate(w, &at)
	text.historyDate(&at, false)
	text.section("Abdominal wall", reportWall(w))
	if got := linesOf(text.String(), "3 cm above the umbilicus"); len(got) != 2 {
		t.Errorf("%q", got)
	}
}

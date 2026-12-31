package main

import (
	"testing"

	"mddb/internal/stats"
	"mddb/internal/wall"
)

func landmarkDistance(mm float64, certain bool) wall.LandmarkDistance {
	return wall.LandmarkDistance{Value: &mm, Certain: certain, Uncertainty: &stats.Uncertainty{PlusMinus: 12, Basis: []stats.Term{{Source: stats.SourceMethod, PlusMinus: 12}}}}
}

// fullMidline has every field. The heights have a name at the first date only.
func fullMidline(widest float64, named bool) wall.Midline {
	at := &wall.MidlineLocation{
		ZMm: 100, Slice: 12, Level: "L3", FromUmbilicusMm: landmarkDistance(12, true), FromXiphoidMm: landmarkDistance(-90, false), NearCostalMargin: true, CostalMarginMm: new(4.0),
	}
	if !named {
		at.Level, at.LevelUnknown = "", "the vertebral column was not measured"
	}
	return wall.Midline{
		Assessable: true, Reason: "partly", Widest: new(wallValue(widest, "mm", 3)), WidestAt: new(placeAt(100)), WidestLocation: at, MedianWidthMm: new(12.0),
		Profile:        []wall.MidlinePoint{{ZMm: 100, Level: "L3", WidthMm: &widest, PlusMinusMm: new(3.0)}, {ZMm: 90}},
		AboveReference: []wall.MidlineSegment{{TopZMm: 120, BottomZMm: 80, TopLevel: "L2", BottomLevel: "L4", LengthMm: wallValue(40, "mm", 6), WidestMm: widest, BeyondMeasurementError: true, AtLeast: true}},
		StandardPlaces: []wall.StandardPlace{
			{Place: wall.PlaceAtUmbilicus, ZMm: new(88.0), Level: "L4", WidthMm: new(wallValue(18, "mm", 3)), Certain: true},
			{Place: wall.PlaceBelowUmbilicus, FromUmbilicusMm: -20, ZMm: new(68.0), Reason: "an edge does not show"},
		},
	}
}

func TestBriefOfTheMidline(t *testing.T) {
	w := fullWall(false)
	w.Xiphoid = &wall.Xiphoid{Tip: placeAt(190), Confidence: 0.75} // found, and doubtful
	b := newDicomWallBrief(w)
	m := b.Midline
	if m.ReferenceMm != 20 || m.WidestAt.FromUmbilicusMm.Value != 12 || *m.WidestAt.FromXiphoidMm.Low != -102 || !m.WidestAt.NearCostalMargin || m.WidestAt.Level != "L3" {
		t.Errorf("%+v", m.WidestAt)
	}
	if len(m.AboveReference) != 1 || m.AboveReference[0].LengthMm.Value != 40 || !m.AboveReference[0].AtLeast || !m.AboveReference[0].BeyondMeasurementError {
		t.Errorf("%+v", m.AboveReference)
	}
	if len(m.StandardPlaces) != 2 || m.StandardPlaces[0].WidthMm.Value != 18 || m.StandardPlaces[1].WidthMm != nil || m.StandardPlaces[1].Reason == "" {
		t.Errorf("%+v", m.StandardPlaces)
	}
	if !b.Umbilicus.Found || !b.Umbilicus.Certain || !b.Xiphoid.Found || b.Xiphoid.Certain {
		t.Errorf("%+v %+v", b.Umbilicus, b.Xiphoid)
	}
	w.Midline.WidestLocation.FromXiphoidMm = wall.LandmarkDistance{Reason: "not in the scan"}
	w.Xiphoid, w.XiphoidReason = nil, "not in the scan"
	if b = newDicomWallBrief(w); b.Midline.WidestAt.FromXiphoidMm != nil || b.Xiphoid.Found || b.Xiphoid.Reason == "" {
		t.Errorf("%+v %+v", b.Midline.WidestAt, b.Xiphoid)
	}
}

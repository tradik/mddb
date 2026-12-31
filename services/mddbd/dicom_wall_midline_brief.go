package main

import "mddb/internal/wall"

// The short form of the distance between the rectus muscles for a language model.

// dicomWallLandmark says whether a landmark was found. Distances from a doubtful
// one are doubtful, too.
type dicomWallLandmark struct {
	Found   bool   `json:"found"`
	Certain bool   `json:"certain"`
	Reason  string `json:"reason,omitempty"`
}

type dicomWallMidline struct {
	Assessable    bool               `json:"assessable"`
	Reason        string             `json:"reason,omitempty"`
	Widest        *dicomSpan         `json:"widest,omitempty"`
	WidestAt      *dicomWallWidestAt `json:"widestAt,omitempty"`
	MedianWidthMm *float64           `json:"medianWidthMm,omitempty"`
	// ReferenceMm is the distance AboveReference goes by.
	ReferenceMm    float64             `json:"referenceMm"`
	AboveReference []dicomWallPart     `json:"aboveReference"`
	StandardPlaces []dicomWallStandard `json:"standardPlaces"`
}

type dicomWallWidestAt struct {
	Voxel        dicomSeed `json:"voxel"`
	Level        string    `json:"level,omitempty"`
	LevelUnknown string    `json:"levelUnknown,omitempty"`
	// FromUmbilicusMm and FromXiphoidMm are positive towards the head, and absent
	// without the landmark.
	FromUmbilicusMm *dicomSpan `json:"fromUmbilicusMm,omitempty"`
	FromXiphoidMm   *dicomSpan `json:"fromXiphoidMm,omitempty"`
	// NearCostalMargin: beside a rib. False does not rule that out.
	NearCostalMargin bool `json:"nearCostalMargin"`
}

type dicomWallPart struct {
	LengthMm    dicomSpan `json:"lengthMm"`
	TopLevel    string    `json:"topLevel,omitempty"`
	BottomLevel string    `json:"bottomLevel,omitempty"`
	WidestMm    float64   `json:"widestMm"`
	// BeyondMeasurementError: the widest place is above the reference by more than
	// its error, so the part is a place to review.
	BeyondMeasurementError bool `json:"beyondMeasurementError"`
	AtLeast                bool `json:"atLeast"`
}

type dicomWallStandard struct {
	Place           string     `json:"place"`
	FromUmbilicusMm float64    `json:"fromUmbilicusMm"`
	Level           string     `json:"level,omitempty"`
	WidthMm         *dicomSpan `json:"widthMm,omitempty"`
	Certain         bool       `json:"certain"`
	Reason          string     `json:"reason,omitempty"`
}

func briefLandmarkDistance(d wall.LandmarkDistance) *dicomSpan {
	if d.Value == nil {
		return nil
	}
	return new(spanOf(*d.Value, "mm", d.Uncertainty))
}

func briefWallPart(p *wall.MidlineSegment) *dicomWallPart {
	if p == nil {
		return nil
	}
	return &dicomWallPart{*wallSpan(&p.LengthMm), p.TopLevel, p.BottomLevel, p.WidestMm, p.BeyondMeasurementError, p.AtLeast}
}

func briefWallMidline(m *wall.Midline, reference float64) dicomWallMidline {
	b := dicomWallMidline{
		Assessable: m.Assessable, Reason: m.Reason, Widest: wallSpan(m.Widest), MedianWidthMm: m.MedianWidthMm, ReferenceMm: reference,
		AboveReference: make([]dicomWallPart, len(m.AboveReference)), StandardPlaces: make([]dicomWallStandard, len(m.StandardPlaces)),
	}
	if at, l := m.WidestAt, m.WidestLocation; at != nil && l != nil {
		b.WidestAt = &dicomWallWidestAt{
			dicomNearestVoxel(at.Voxel), l.Level, l.LevelUnknown, briefLandmarkDistance(l.FromUmbilicusMm), briefLandmarkDistance(l.FromXiphoidMm), l.NearCostalMargin,
		}
	}
	for i := range m.AboveReference {
		b.AboveReference[i] = *briefWallPart(&m.AboveReference[i])
	}
	for i := range m.StandardPlaces {
		p := &m.StandardPlaces[i]
		b.StandardPlaces[i] = dicomWallStandard{p.Place, p.FromUmbilicusMm, p.Level, wallSpan(p.WidthMm), p.Certain, p.Reason}
	}
	return b
}

package main

import (
	"mddb/internal/stats"
	"mddb/internal/wall"
)

// The short forms of the wall for a language model.

// dicomSpan is a value with the interval the true one is expected in.
type dicomSpan struct {
	Value float64  `json:"value"`
	Unit  string   `json:"unit,omitempty"`
	Low   *float64 `json:"low,omitempty"`
	High  *float64 `json:"high,omitempty"`
}

func spanOf(value float64, unit string, u *stats.Uncertainty) dicomSpan {
	s := dicomSpan{Value: value, Unit: unit}
	if u != nil {
		s.Low, s.High = new(roundTo(value-u.PlusMinus, 2)), new(roundTo(value+u.PlusMinus, 2))
	}
	return s
}

func wallSpan(v *wall.Value) *dicomSpan {
	if v == nil {
		return nil
	}
	return new(spanOf(v.Value, v.Unit, v.Uncertainty))
}

type dicomWallBrief struct {
	PlacesToReview []dicomWallPlace `json:"placesToReview"`
	// UnclearPlaces and StomaLike are numbers of places that are no suggestions.
	UnclearPlaces  int               `json:"unclearPlaces"`
	StomaLike      int               `json:"stomaLike"`
	AssessedShare  float64           `json:"assessedShare"`
	NotAssessed    []wall.Arc        `json:"notAssessed"`
	Midline        dicomWallMidline  `json:"midline"`
	Groin          dicomWallGroin    `json:"groin"`
	Hiatus         dicomWallHiatus   `json:"hiatus"`
	Umbilicus      dicomWallLandmark `json:"umbilicus"`
	Xiphoid        dicomWallLandmark `json:"xiphoid"`
	SubcutaneousMm float64           `json:"subcutaneousMm"`
	SliceMm        float64           `json:"sliceMm"`
	Warnings       []string          `json:"warnings"`
	Limits         []string          `json:"limits"`
}

type dicomWallPlace struct {
	Kind         string               `json:"kind"`
	Location     string               `json:"location"`
	Side         string               `json:"side,omitempty"`
	Level        string               `json:"level,omitempty"`
	Clock        float64              `json:"clock,omitempty"`
	Centre       dicomSeed            `json:"centre"`
	Measurements map[string]dicomSpan `json:"measurements"`
	Contents     *wall.Contents       `json:"contents,omitempty"`
	// MidlineSegment is the part of the midline a midlineSeparation is about.
	MidlineSegment *dicomWallPart `json:"midlineSegment,omitempty"`
	Reasons        []string       `json:"reasons"`
	// Confidence says how clearly the pictures show the place; it is no
	// probability.
	Confidence float64 `json:"confidence"`
}

type dicomWallGroin struct {
	Assessable     bool       `json:"assessable"`
	Reason         string     `json:"reason,omitempty"`
	LeftCalibreMm  *dicomSpan `json:"leftCalibreMm,omitempty"`
	RightCalibreMm *dicomSpan `json:"rightCalibreMm,omitempty"`
	// LeftReason and RightReason say why a side has no diameter.
	LeftReason  string     `json:"leftReason,omitempty"`
	RightReason string     `json:"rightReason,omitempty"`
	AsymmetryMl *dicomSpan `json:"asymmetryMl,omitempty"`
}

type dicomWallHiatus struct {
	Assessable bool       `json:"assessable"`
	Reason     string     `json:"reason,omitempty"`
	AboveMm    *dicomSpan `json:"aboveMm,omitempty"`
	WidthMm    *dicomSpan `json:"widthMm,omitempty"`
}

func newDicomWallBrief(w *wall.Wall) dicomWallBrief {
	b := dicomWallBrief{
		PlacesToReview: make([]dicomWallPlace, len(w.PlacesToReview)), UnclearPlaces: len(w.UnclearPlaces), StomaLike: len(w.StomaLike),
		AssessedShare: w.AssessedShare, NotAssessed: w.NotAssessed, Umbilicus: dicomWallLandmark{Reason: w.UmbilicusReason}, Xiphoid: dicomWallLandmark{Reason: w.XiphoidReason}, SubcutaneousMm: w.SubcutaneousMm, SliceMm: w.SliceMm,
		Midline:  briefWallMidline(&w.Midline, w.Options.MidlineReferenceMm),
		Groin:    dicomWallGroin{Assessable: w.Groin.Assessable, Reason: w.Groin.Reason, AsymmetryMl: wallSpan(w.Groin.AsymmetryMl)},
		Hiatus:   dicomWallHiatus{w.Hiatus.Assessable, w.Hiatus.Reason, wallSpan(w.Hiatus.AboveMm), wallSpan(w.Hiatus.WidthMm)},
		Warnings: w.Warnings, Limits: w.Limits,
	}
	if x := w.Xiphoid; x != nil {
		b.Xiphoid = dicomWallLandmark{true, x.Certain, ""}
	}
	if u := w.Umbilicus; u != nil {
		b.Umbilicus = dicomWallLandmark{true, u.Certain, u.Reason}
	}
	if g := w.Groin.Left; g != nil {
		b.Groin.LeftCalibreMm, b.Groin.LeftReason = wallSpan(g.CalibreMm), g.Reason
	}
	if g := w.Groin.Right; g != nil {
		b.Groin.RightCalibreMm, b.Groin.RightReason = wallSpan(g.CalibreMm), g.Reason
	}
	for i := range w.PlacesToReview {
		p := &w.PlacesToReview[i]
		values := map[string]dicomSpan{}
		for name, v := range p.Measurements {
			values[name] = *wallSpan(&v)
		}
		b.PlacesToReview[i] = dicomWallPlace{
			p.Kind, p.Location, p.Side, p.Level, p.Clock, dicomNearestVoxel(p.Centre.Voxel), values, p.Contents, briefWallPart(p.Segment), p.Reasons, p.Confidence,
		}
	}
	return b
}

type dicomWallChanges struct {
	AlignedBy string                 `json:"alignedBy"`
	Places    []dicomWallPlaceChange `json:"places"`
	Midline   *dicomSpanChange       `json:"midline,omitempty"`
	Warnings  []string               `json:"warnings"`
}

type dicomWallPlaceChange struct {
	Status   string            `json:"status"`
	Kind     string            `json:"kind"`
	Location string            `json:"location"`
	Side     string            `json:"side,omitempty"`
	Level    string            `json:"level,omitempty"`
	Changes  []dicomSpanChange `json:"changes"`
}

// dicomSpanChange is a measurement at two dates with the interval of the change.
type dicomSpanChange struct {
	dicomDifference
	Low  *float64 `json:"low,omitempty"`
	High *float64 `json:"high,omitempty"`
	// Beyond is absent for a change that is not held against its error.
	Beyond *bool `json:"beyondMeasurementError,omitempty"`
}

func wallChange(c *wall.Change) dicomSpanChange {
	s := spanOf(c.Change, c.Unit, c.Uncertainty)
	return dicomSpanChange{dicomDifference{c.Measurement, c.Unit, c.Before, c.After, c.Change}, s.Low, s.High, c.BeyondMeasurementError}
}

func briefWallChanges(c *wall.Comparison) dicomWallChanges {
	b := dicomWallChanges{AlignedBy: c.AlignedBy, Places: make([]dicomWallPlaceChange, len(c.Places)), Warnings: c.Warnings}
	for i := range c.Places {
		p := &c.Places[i]
		b.Places[i] = dicomWallPlaceChange{p.Status, p.Kind, p.Location, p.Side, p.Level, make([]dicomSpanChange, len(p.Changes))}
		for j := range p.Changes {
			b.Places[i].Changes[j] = wallChange(&p.Changes[j])
		}
	}
	if c.Midline != nil {
		b.Midline = new(wallChange(c.Midline))
	}
	return b
}

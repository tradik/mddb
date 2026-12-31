package main

import (
	"mddb/internal/aorta"
	"mddb/internal/stats"
)

// The short forms of the aorta.

type dicomAortaBrief struct {
	Contrast     bool     `json:"contrast"`
	SliceMm      float64  `json:"sliceMm"`
	LumenHu      float64  `json:"lumenHu"`
	Confidence   float64  `json:"confidence"`
	Warnings     []string `json:"warnings"`
	ZonesCertain bool     `json:"zonesCertain"`
	ZoneBasis    string   `json:"zoneBasis"`
	// Stations is the number of cross-sections, 5 mm apart.
	Stations         int              `json:"stations"`
	LengthMm         float64          `json:"lengthMm"`
	ClearMm          float64          `json:"clearMm"`
	Tortuosity       float64          `json:"tortuosity"`
	MaxMm            float64          `json:"maxMm"`
	CalciumVolumeMm3 float64          `json:"calciumVolumeMm3"`
	CalciumScore     *float64         `json:"calciumScore,omitempty"`
	NoScoreReason    string           `json:"noScoreReason,omitempty"`
	Uncertainty      dicomErrors      `json:"uncertainty"`
	Zones            []dicomAortaZone `json:"zones"`
	// Iliacs are the common iliac arteries, empty when they do not show.
	Iliacs         []dicomAortaZone `json:"iliacs"`
	PlacesToReview []dicomPlaceMark `json:"placesToReview"`
}

// dicomAortaZone is the largest diameter of a part.
type dicomAortaZone struct {
	Name        string            `json:"name"`
	MaxMm       float64           `json:"maxMm"`
	Uncertainty aorta.Uncertainty `json:"uncertainty"`
}

// dicomPlaceMark is a mark at a part of the aorta.
type dicomPlaceMark struct {
	Zone  string `json:"zone"`
	Level string `json:"level"`
	dicomMark
	Uncertainty stats.Uncertainty `json:"uncertainty"`
	Beyond      bool              `json:"beyondMeasurementError"`
}

func newDicomAortaBrief(a *aorta.Aorta) dicomAortaBrief {
	s := &a.Summary
	b := dicomAortaBrief{
		Contrast: a.Contrast, SliceMm: a.SliceMm, LumenHu: a.LumenHu, Confidence: a.Confidence, Warnings: a.Warnings,
		ZonesCertain: a.ZonesCertain, ZoneBasis: a.ZoneBasis, Stations: len(a.Stations),
		LengthMm: s.LengthMm, ClearMm: s.ClearMm, Tortuosity: s.Tortuosity, MaxMm: s.MaxMm,
		CalciumVolumeMm3: a.Calcium.VolumeMm3, CalciumScore: a.Calcium.Score, NoScoreReason: a.Calcium.NoScoreReason,
		Uncertainty: dicomErrors{
			"lengthMm": &s.LengthUncertainty, "tortuosity": &s.TortuosityUncertainty, "maxMm": &s.MaxUncertainty,
			"calciumVolumeMm3": &a.Calcium.VolumeUncertainty, "calciumScore": a.Calcium.ScoreUncertainty,
		}.known(),
		Zones: make([]dicomAortaZone, len(s.Zones)), Iliacs: []dicomAortaZone{}, PlacesToReview: make([]dicomPlaceMark, len(a.PlacesToReview)),
	}
	for i, z := range s.Zones {
		b.Zones[i] = dicomAortaZone{string(z.Zone), z.MaxMm, z.Uncertainty}
	}
	if at := a.Bifurcation; at != nil {
		for _, side := range []struct {
			name  string
			iliac *aorta.Iliac
		}{{"left", at.LeftIliac}, {"right", at.RightIliac}} {
			if side.iliac != nil {
				b.Iliacs = append(b.Iliacs, dicomAortaZone{side.name, side.iliac.MaxMm, side.iliac.DiameterUncertainty})
			}
		}
	}
	for i := range a.PlacesToReview {
		r := &a.PlacesToReview[i]
		b.PlacesToReview[i] = dicomPlaceMark{string(r.Zone), r.Level, dicomMark{
			r.Kind, r.Measurement, r.Value, r.Unit, r.Comparison, r.Threshold, r.Reason, dicomNearestVoxel(r.Centre.Voxel),
		}, r.Uncertainty, r.BeyondMeasurementError}
	}
	return b
}

type dicomAortaChange struct {
	// Zone and Level place a part of the aorta, and are empty for the whole.
	Zone  string `json:"zone"`
	Level string `json:"level"`
	dicomDifference
	PerYear     *float64          `json:"perYear,omitempty"`
	Threshold   float64           `json:"threshold"`
	Uncertainty stats.Uncertainty `json:"uncertainty"`
	Beyond      bool              `json:"beyondMeasurementError"`
}

func briefAortaChanges(c *aorta.Comparison) dicomPairBrief[dicomAortaChange, dicomAortaChange] {
	brief := func(v *aorta.Change) dicomAortaChange {
		out := dicomAortaChange{
			dicomDifference: dicomDifference{v.Measurement, v.Unit, v.Before, v.After, v.Change},
			Threshold:       v.Threshold, Uncertainty: v.Uncertainty, Beyond: v.BeyondMeasurementError,
		}
		if v.Segment >= 0 {
			out.Zone, out.Level = string(c.Segments[v.Segment].Zone), c.Segments[v.Segment].Level
		}
		if v.PerYear != nil {
			out.PerYear = &v.PerYear.Value
		}
		return out
	}
	b := dicomPairBrief[dicomAortaChange, dicomAortaChange]{MatchedBy: c.MatchedBy, Warnings: c.Warnings, Overall: []dicomAortaChange{}, ChangesToReview: []dicomAortaChange{}}
	for i := range c.Maximum {
		b.Overall = append(b.Overall, brief(&c.Maximum[i]))
	}
	if c.Calcium != nil {
		b.Overall = append(b.Overall, brief(c.Calcium))
	}
	for i := range c.ChangesToReview {
		b.ChangesToReview = append(b.ChangesToReview, brief(&c.ChangesToReview[i]))
	}
	return b
}

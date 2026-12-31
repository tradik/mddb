package main

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/vessels"
)

// The short forms of the vessels for a language model, without the cross-sections.

type dicomVesselsBrief struct {
	Contrast          dicomVesselContrast `json:"contrast"`
	TreeAvailable     bool                `json:"treeAvailable"`
	TreeReason        string              `json:"treeReason,omitempty"`
	TreeStatement     string              `json:"treeStatement"`
	SmallestCalibreMm float64             `json:"smallestCalibreMm"`
	Systems           []dicomVesselSystem `json:"systems"`
	VenaCava          *dicomVenaCavaBrief `json:"venaCava,omitempty"`
	Calcium           dicomVesselCalcium  `json:"calcium"`
	Variants          []string            `json:"variants"`
	PlacesToReview    []dicomVesselPlace  `json:"placesToReview"`
	Warnings          []string            `json:"warnings"`
	Limits            []string            `json:"limits"`
}

type dicomVesselContrast struct {
	State      string     `json:"state"`
	Statement  string     `json:"statement"`
	AortaHu    dicomSpan  `json:"aortaHu"`
	VenaCavaHu *dicomSpan `json:"venaCavaHu,omitempty"`
	PortalHu   *dicomSpan `json:"portalHu,omitempty"`
}

type dicomVesselSystem struct {
	System    string `json:"system"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Statement string `json:"statement"`
	// Vessels are those with a name, Unnamed is the number of the others.
	Vessels    []dicomVesselBrief      `json:"vessels"`
	Unnamed    int                     `json:"unnamed"`
	Coverage   string                  `json:"coverage"`
	Unresolved []dicomVesselUnresolved `json:"unresolved"`
}

type dicomVesselBrief struct {
	Name     string    `json:"name"`
	Basis    string    `json:"basis"`
	LengthMm dicomSpan `json:"lengthMm"`
	// OriginMm is the diameter behind the origin, TypicalMm that of the whole
	// vessel. NarrowestPercent is where the vessel is narrowest against itself,
	// whether it is marked or not.
	OriginMm         *dicomSpan `json:"originMm,omitempty"`
	TypicalMm        *dicomSpan `json:"typicalMm,omitempty"`
	NarrowestPercent *dicomSpan `json:"narrowestPercent,omitempty"`
	CalciumMm3       dicomSpan  `json:"calciumMm3"`
}

type dicomVesselUnresolved struct {
	Name      string    `json:"name"`
	Centre    dicomSeed `json:"centre"`
	Statement string    `json:"statement"`
}

type dicomVenaCavaBrief struct {
	// Approximate: only fat beside it shows where it ends.
	Approximate   bool `json:"approximate"`
	BoundaryClear bool `json:"boundaryClear"`
	Stations      int  `json:"stations"`
}

type dicomVesselCalcium struct {
	VolumeMm3 dicomSpan `json:"volumeMm3"`
	// Deposits is their number. ElsewhereMm3 is the volume of those where no vessel
	// is known to run; it is not in volumeMm3.
	Deposits     int     `json:"deposits"`
	ElsewhereMm3 float64 `json:"elsewhereMm3"`
}

type dicomVesselPlace struct {
	Kind        string     `json:"kind"`
	System      string     `json:"system"`
	Name        string     `json:"name"`
	DistanceMm  float64    `json:"distanceMm"`
	Measurement string     `json:"measurement"`
	Value       dicomSpan  `json:"value"`
	Comparison  *dicomSpan `json:"comparison,omitempty"`
	Threshold   float64    `json:"threshold"`
	Beyond      bool       `json:"beyondMeasurementError"`
	Reasons     []string   `json:"reasons"`
	Centre      dicomSeed  `json:"centre"`
	// Confidence is the part of the checks that passed; it is no probability.
	Confidence float64 `json:"confidence"`
}

func measuredSpan(v *measured.Value, unit string) *dicomSpan {
	if v == nil {
		return nil
	}
	return &dicomSpan{v.Value, unit, &v.Uncertainty.Low, &v.Uncertainty.High}
}

func newDicomVesselsBrief(v *vessels.Vessels) dicomVesselsBrief {
	c := &v.Contrast
	out := dicomVesselsBrief{
		Contrast:      dicomVesselContrast{c.State, c.Statement, *measuredSpan(&c.AortaHu, "HU"), measuredSpan(c.VenaCavaHu, "HU"), measuredSpan(c.PortalHu, "HU")},
		TreeAvailable: v.TreeAvailable, TreeReason: v.TreeReason, TreeStatement: v.TreeStatement, SmallestCalibreMm: v.SmallestCalibreMm,
		Systems: make([]dicomVesselSystem, len(v.Systems)), Variants: v.Variants, PlacesToReview: make([]dicomVesselPlace, len(v.PlacesToReview)),
		Calcium:  dicomVesselCalcium{VolumeMm3: *measuredSpan(&v.Calcium.VolumeMm3, "mm3"), Deposits: len(v.Calcium.Spots) + v.Calcium.Omitted},
		Warnings: v.Warnings, Limits: v.Limits,
	}
	if x := v.VenaCava; x != nil {
		out.VenaCava = &dicomVenaCavaBrief{x.Approximate, x.BoundaryClear, len(x.Stations)}
	}
	for i := range v.Calcium.Spots {
		if s := &v.Calcium.Spots[i]; !s.ExpectedCourse {
			out.Calcium.ElsewhereMm3 += s.VolumeMm3
		}
	}
	out.Calcium.ElsewhereMm3 = roundTo(out.Calcium.ElsewhereMm3, 1)
	for i := range v.Systems {
		out.Systems[i] = briefSystem(&v.Systems[i])
	}
	for i := range v.PlacesToReview {
		p := &v.PlacesToReview[i]
		out.PlacesToReview[i] = dicomVesselPlace{
			p.Kind, p.System, p.Name, p.DistanceMm, p.Measurement, *measuredSpan(&p.Value, p.Unit), measuredSpan(p.Comparison, "mm"), p.Threshold,
			p.BeyondMeasurementError, p.Reasons, dicomNearestVoxel(p.Centre.Voxel), p.Confidence,
		}
	}
	return out
}

func briefSystem(s *vessels.System) dicomVesselSystem {
	out := dicomVesselSystem{
		System: s.System, Available: s.Available, Reason: s.Reason, Statement: s.Statement, Vessels: []dicomVesselBrief{}, Coverage: s.Coverage.Statement,
		Unresolved: make([]dicomVesselUnresolved, len(s.Coverage.Unresolved)),
	}
	for i := range s.Vessels {
		x := &s.Vessels[i]
		if x.Name == vessels.NameUnnamed {
			out.Unnamed++
			continue
		}
		b := dicomVesselBrief{x.Name, x.Basis, *measuredSpan(&x.LengthMm, "mm"), measuredSpan(x.OriginMm, "mm"), measuredSpan(x.TypicalMm, "mm"), nil, *measuredSpan(&x.CalciumMm3, "mm3")}
		if x.Narrowest != nil {
			b.NarrowestPercent = measuredSpan(&x.Narrowest.DiameterPercent, "%")
		}
		out.Vessels = append(out.Vessels, b)
	}
	for i := range s.Coverage.Unresolved {
		u := &s.Coverage.Unresolved[i]
		out.Unresolved[i] = dicomVesselUnresolved{u.Name, dicomNearestVoxel(u.Centre.Voxel), u.Statement}
	}
	return out
}

type dicomVesselsChanges struct {
	// Phase is the state of the contrast agent at both dates. With none only calcium
	// is compared.
	Phase   string              `json:"phase"`
	Calcium dicomVesselChange   `json:"calcium"`
	Vessels []dicomVesselChange `json:"vessels"`
	// OnlyBefore and OnlyAfter can come from the scan.
	OnlyBefore      []string            `json:"onlyBefore"`
	OnlyAfter       []string            `json:"onlyAfter"`
	ChangesToReview []dicomVesselChange `json:"changesToReview"`
	Warnings        []string            `json:"warnings"`
}

type dicomVesselChange struct {
	// Vessel is empty for all together.
	Vessel string `json:"vessel"`
	dicomJudgedChange
	PerYear   *float64 `json:"perYear,omitempty"`
	Threshold float64  `json:"threshold"`
}

func briefVesselsChanges(c *vessels.Comparison) dicomVesselsChanges {
	brief := func(v *vessels.Change) dicomVesselChange {
		out := dicomVesselChange{v.Vessel, bowelChange(v.Measurement, v.Unit, &v.Values), nil, v.Threshold}
		if v.PerYear != nil {
			out.PerYear = &v.PerYear.PerYear
		}
		return out
	}
	b := dicomVesselsChanges{
		Phase: c.Phase, Calcium: brief(&c.Calcium), Vessels: []dicomVesselChange{}, OnlyBefore: c.OnlyBefore, OnlyAfter: c.OnlyAfter,
		ChangesToReview: make([]dicomVesselChange, len(c.ChangesToReview)), Warnings: c.Warnings,
	}
	for i := range c.Vessels {
		for j := range c.Vessels[i].Changes {
			b.Vessels = append(b.Vessels, brief(&c.Vessels[i].Changes[j]))
		}
	}
	for i := range c.ChangesToReview {
		b.ChangesToReview[i] = brief(&c.ChangesToReview[i])
	}
	return b
}

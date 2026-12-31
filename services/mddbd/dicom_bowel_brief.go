package main

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bowel"
)

// The short forms of the bowel for a language model.

type dicomBowelBrief struct {
	// Coverage comes first: it says how much of the bowel the rest is about.
	Coverage       dicomBowelCoverage       `json:"coverage"`
	PlacesToReview []dicomBowelPlace        `json:"placesToReview"`
	Contents       map[string]dicomInterval `json:"contents"`
	// Segments is the number of parts that were followed, Widest the largest
	// calibre of each class.
	Segments int                `json:"segments"`
	Widest   []dicomBowelWidest `json:"widest"`
	// GasFluidLevels, GasUnclear and StomaLike are numbers of places. The last two
	// are no suggestions.
	GasFluidLevels         int                `json:"gasFluidLevels"`
	GasUnclear             int                `json:"gasUnclear"`
	StomaLike              int                `json:"stomaLike"`
	OutpouchingsByQuadrant map[string]float64 `json:"outpouchingsByQuadrant"`
	OutpouchingsAssessed   float64            `json:"outpouchingsAssessed"`
	GravityBasis           string             `json:"gravityBasis"`
	SliceMm                float64            `json:"sliceMm"`
	Warnings               []string           `json:"warnings"`
	Limits                 []string           `json:"limits"`
}

type dicomBowelCoverage struct {
	TracedMl    float64       `json:"tracedMl"`
	BowelLikeMl float64       `json:"bowelLikeMl"`
	TracedShare dicomInterval `json:"tracedShare"`
	Statement   string        `json:"statement"`
}

type dicomBowelPlace struct {
	Kind         string                   `json:"kind"`
	Segment      int                      `json:"segment"`
	Class        string                   `json:"class,omitempty"`
	Quadrant     string                   `json:"quadrant"`
	Location     string                   `json:"location,omitempty"`
	Centre       dicomSeed                `json:"centre"`
	Measurements map[string]dicomInterval `json:"measurements"`
	ComparedWith bowel.Mark               `json:"comparedWith"`
	Reasons      []string                 `json:"reasons"`
	// Confidence says how clearly the pictures show the place; it is no
	// probability.
	Confidence float64 `json:"confidence"`
}

type dicomBowelWidest struct {
	Class     string        `json:"class"`
	Segment   int           `json:"segment"`
	Quadrant  string        `json:"quadrant"`
	CalibreMm dicomInterval `json:"calibreMm"`
}

// dicomInterval is a value whose name holds the unit, with the interval the true
// one is expected in.
type dicomInterval struct {
	Value float64 `json:"value"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
}

func bowelSpan(v *measured.Value) dicomInterval {
	return dicomInterval{v.Value, v.Uncertainty.Low, v.Uncertainty.High}
}

func newDicomBowelBrief(b *bowel.Bowel) dicomBowelBrief {
	c := &b.Contents
	out := dicomBowelBrief{
		Coverage:       dicomBowelCoverage{b.Coverage.TracedMl, b.Coverage.BowelLikeMl, bowelSpan(&b.Coverage.TracedShare), b.Coverage.Statement},
		PlacesToReview: make([]dicomBowelPlace, len(b.PlacesToReview)),
		Contents: map[string]dicomInterval{
			"gasMl": bowelSpan(&c.GasMl), "fluidMl": bowelSpan(&c.FluidMl), "denseMl": bowelSpan(&c.DenseMl), "stoolMl": bowelSpan(&c.StoolMl),
			"contrastMl": bowelSpan(&c.ContrastMl), "gasOutsideBowelMl": bowelSpan(&b.GasOutsideBowelMl),
		},
		Segments: len(b.Segments), Widest: make([]dicomBowelWidest, len(b.Widest)), GasFluidLevels: len(b.Levels), GasUnclear: len(b.GasUnclear),
		StomaLike: len(b.StomaLike), OutpouchingsByQuadrant: map[string]float64{}, OutpouchingsAssessed: b.OutpouchingsAssessed,
		GravityBasis: b.GravityBasis, SliceMm: b.SliceMm, Warnings: b.Warnings, Limits: b.Limits,
	}
	for i := range b.PlacesToReview {
		p := &b.PlacesToReview[i]
		values := map[string]dicomInterval{}
		for name, v := range p.Measurements {
			values[name] = bowelSpan(&v)
		}
		out.PlacesToReview[i] = dicomBowelPlace{
			p.Kind, p.Segment, p.Class, p.Quadrant, p.Location, dicomNearestVoxel(p.Centre.Voxel), values, p.ComparedWith, p.Reasons, p.Confidence,
		}
	}
	for i := range b.Widest {
		w := &b.Widest[i]
		out.Widest[i] = dicomBowelWidest{w.Class, w.Segment, w.Quadrant, bowelSpan(&w.CalibreMm)}
	}
	for i := range b.PouchesByArea {
		out.OutpouchingsByQuadrant[b.PouchesByArea[i].Quadrant] = b.PouchesByArea[i].Count.Value
	}
	return out
}

type dicomBowelChanges struct {
	AlignedBy string `json:"alignedBy"`
	// HourToHour are the contents and calibres. Another content at the time of the
	// scan changes them, so none of them is marked.
	HourToHour []dicomJudgedChange `json:"hourToHour"`
	// Outpouchings and CalibreChanges last, and are matched between the dates.
	Outpouchings   []dicomBowelPouches `json:"outpouchings"`
	CalibreChanges []dicomBowelChange  `json:"calibreChanges"`
	Warnings       []string            `json:"warnings"`
	Limits         []string            `json:"limits"`
}

type dicomBowelPouches struct {
	Quadrant string            `json:"quadrant"`
	Status   string            `json:"status"`
	Count    dicomJudgedChange `json:"count"`
}

type dicomBowelChange struct {
	Status string `json:"status"`
	// ApartMm and CalibreRatio are absent for a place of one date.
	ApartMm      *float64           `json:"apartMm,omitempty"`
	CalibreRatio *dicomJudgedChange `json:"calibreRatio,omitempty"`
}

// dicomJudgedChange says in NotJudged why a change is not held against its error,
// empty for one that is.
type dicomJudgedChange struct {
	dicomSpanChange
	NotJudged string `json:"notJudged"`
}

func bowelChange(name, unit string, c *measured.Change) dicomJudgedChange {
	out := dicomJudgedChange{dicomSpanChange{
		dicomDifference{name, unit, c.Before.Value, c.After.Value, c.Change}, &c.Uncertainty.Low, &c.Uncertainty.High, &c.BeyondMeasurementError,
	}, c.NotJudged}
	if c.NotJudged != "" {
		out.Beyond = nil
	}
	return out
}

func briefBowelChanges(c *bowel.Comparison) dicomBowelChanges {
	b := dicomBowelChanges{
		AlignedBy: c.AlignedBy, Outpouchings: make([]dicomBowelPouches, len(c.Outpouchings)), CalibreChanges: make([]dicomBowelChange, len(c.CalibreChanges)),
		Warnings: c.Warnings, Limits: c.Limits,
	}
	for _, v := range bowelPassing(c) {
		b.HourToHour = append(b.HourToHour, bowelChange(v.name, dicomReportCatalog[v.name].unit, v.change))
	}
	for i := range c.Widest {
		if w := &c.Widest[i]; w.CalibreMm != nil {
			b.HourToHour = append(b.HourToHour, bowelChange(w.Class+" calibre", "mm", w.CalibreMm))
		}
	}
	for i := range c.Outpouchings {
		p := &c.Outpouchings[i]
		b.Outpouchings[i] = dicomBowelPouches{p.Quadrant, p.Status, bowelChange("count", "", &p.Count)}
	}
	for i := range c.CalibreChanges {
		p := &c.CalibreChanges[i]
		b.CalibreChanges[i] = dicomBowelChange{Status: p.Status, ApartMm: p.ApartMm}
		if p.CalibreRatio != nil {
			b.CalibreChanges[i].CalibreRatio = new(bowelChange(bowel.MeasureRatio, "", p.CalibreRatio))
		}
	}
	return b
}

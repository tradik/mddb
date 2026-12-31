package main

import (
	"mddb/internal/appendix"
	"mddb/internal/bodycomp/measured"
)

// The short forms of the appendix for a language model: without the cross-sections.

type dicomAppendixBrief struct {
	// Status, Statement and Reasons come first: they say whether anything below is
	// about the appendix.
	Status          string            `json:"status"`
	Statement       string            `json:"statement"`
	Reasons         []appendix.Reason `json:"reasons"`
	Confidence      float64           `json:"confidence"`
	Checks          []appendix.Check  `json:"checks"`
	OtherCandidates int               `json:"otherCandidates"`
	PlacesToReview  []dicomTissueMark `json:"placesToReview"`
	// Measures has largestDiameterMm, lengthMm, wallMm and fatDifferenceHu, each
	// only when it was measured.
	Measures map[string]dicomInterval `json:"measures"`
	// FatRaised is absent when the fat was not measured.
	FatRaised *bool                  `json:"fatRaised,omitempty"`
	Content   appendix.Content       `json:"content"`
	FreeFluid dicomAppendixFreeFluid `json:"freeFluid"`
	Position  dicomAppendixPosition  `json:"position"`
	Assessed  []string               `json:"assessed"`
	// NotAssessed is what the result says nothing about.
	NotAssessed []string `json:"notAssessed"`
	Warnings    []string `json:"warnings"`
	Limits      []string `json:"limits"`
}

// dicomAppendixPosition has a name, or the reason why there is none.
type dicomAppendixPosition struct {
	Name   *string `json:"name,omitempty"`
	Reason string  `json:"reason,omitempty"`
}

type dicomAppendixFreeFluid struct {
	Assessed  bool   `json:"assessed"`
	Pockets   int    `json:"pockets"`
	Statement string `json:"statement"`
}

// dicomTissueMark is a place to review.
type dicomTissueMark struct {
	Kind         string                   `json:"kind"`
	Centre       dicomSeed                `json:"centre"`
	Measurements map[string]dicomInterval `json:"measurements"`
	Reasons      []string                 `json:"reasons"`
	// Confidence says how clearly the pictures show the place; it is no
	// probability.
	Confidence float64 `json:"confidence"`
}

func spansOf(values map[string]measured.Value) map[string]dicomInterval {
	out := map[string]dicomInterval{}
	for name, v := range values {
		out[name] = bowelSpan(&v)
	}
	return out
}

func newDicomAppendixBrief(a *appendix.Appendix) dicomAppendixBrief {
	out := dicomAppendixBrief{
		Status: a.Status, Statement: a.Statement, Reasons: a.Reasons, Confidence: a.Confidence, Checks: a.Checks, OtherCandidates: a.OtherCandidates,
		PlacesToReview: make([]dicomTissueMark, len(a.PlacesToReview)), Measures: map[string]dicomInterval{}, FatRaised: a.Fat.Raised, Content: a.Content,
		FreeFluid: dicomAppendixFreeFluid{a.FreeFluid.Assessed, len(a.FreeFluid.Pockets), a.FreeFluid.Statement}, Position: dicomAppendixPosition(a.Position),
		Assessed: a.Assessed, NotAssessed: a.NotAssessed, Warnings: a.Warnings, Limits: a.Limits,
	}
	for name, v := range map[string]*appendix.Value{
		"largestDiameterMm": a.LargestDiameterMm, "lengthMm": a.LengthMm, "wallMm": a.Wall.ThicknessMm, "fatDifferenceHu": a.Fat.DifferenceHu,
	} {
		if v != nil {
			out.Measures[name] = bowelSpan(v)
		}
	}
	for i := range a.PlacesToReview {
		p := &a.PlacesToReview[i]
		out.PlacesToReview[i] = dicomTissueMark{
			Kind: p.Kind, Centre: dicomNearestVoxel(p.Centre.Voxel), Measurements: spansOf(p.Measurements), Reasons: p.Reasons, Confidence: p.Confidence,
		}
	}
	return out
}

type dicomAppendixChanges struct {
	Status         string               `json:"status"`
	StatusBefore   string               `json:"statusBefore"`
	StatusAfter    string               `json:"statusAfter"`
	Changes        []dicomJudgedChange  `json:"changes"`
	Appendicoliths appendix.CountChange `json:"possibleAppendicoliths"`
	Warnings       []string             `json:"warnings"`
	Limits         []string             `json:"limits"`
}

func briefAppendixChanges(c *appendix.Comparison) dicomAppendixChanges {
	return dicomAppendixChanges{
		Status: c.Status, StatusBefore: c.StatusBefore, StatusAfter: c.StatusAfter, Changes: judgedChanges(appendixChanges(c)),
		Appendicoliths: c.Appendicoliths, Warnings: c.Warnings, Limits: c.Limits,
	}
}

// judgedChanges are the changes there are, with the units of the report.
func judgedChanges(all []dicomNamedChange) []dicomJudgedChange {
	out := []dicomJudgedChange{}
	for _, v := range all {
		if v.change != nil {
			out = append(out, bowelChange(joinWords(v.name, v.at), dicomReportCatalog[v.name].unit, v.change))
		}
	}
	return out
}

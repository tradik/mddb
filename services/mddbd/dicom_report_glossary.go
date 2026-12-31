package main

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"mddb/internal/aorta"
	"mddb/internal/review"
	"mddb/internal/segmenter"
	"mddb/internal/stats"
)

// The words the text of a report has for codes, and its glossary: the word, the
// name of the field in the JSON form, and what it means.

// dicomErrorLabels are the words for the sources of an error. The body and the
// stones have theirs in words already.
var dicomErrorLabels = map[string]string{
	stats.SourceVoxel: "voxel size", stats.SourceThreshold: "threshold of the outline", stats.SourceNoise: "effect of the noise",
	stats.SourceMethod: "error of the method", stats.SourceRegistration: "laying the scans on each other", stats.SourceCalibration: "calibration of the scanner",
	stats.SourceBefore: "error of the earlier value", stats.SourceAfter: "error of the later value",
	stats.SourceFirst: "error of the first value", stats.SourceSecond: "error of the second value", dicomSourceBirthYear: "birthday not known",

	aorta.SourceObliquity: "angle of the cross-section", aorta.SourceSharpness: "sharpness of the wall", aorta.SourceHidden: "part of the wall that does not show",
	aorta.SourceCentreline: "course of the axis", aorta.SourceSpread: "spread around the line", aorta.SourceEnds: "ends of the measured part",
	aorta.SourceReference: "vessel beside it", aorta.SourceMatching: "matching of the two scans",
}

var dicomErrorMeanings = map[string]string{
	stats.SourceVoxel:        "The edge of what was measured lies somewhere inside a voxel.",
	stats.SourceThreshold:    "How much the value changes when the limit that decides about the outline is moved.",
	stats.SourceNoise:        "Twice the standard error that the noise of the scan leaves in a mean.",
	stats.SourceMethod:       "The known error of the way the value is worked out.",
	stats.SourceRegistration: "What is left between the outlines of two dates after one was laid on the other.",
	stats.SourceCalibration:  "How far the density of the same tissue differs between two scans.",
	stats.SourceBefore:       "The measurement error at the earlier date.",
	stats.SourceAfter:        "The measurement error at the later date.",
	stats.SourceFirst:        "The measurement error of the first of two values of one date.",
	stats.SourceSecond:       "The measurement error of the second of two values of one date.",
	dicomSourceBirthYear:     "Only the year of birth is stated.",
	aorta.SourceObliquity:    "The cross-section may not be at a right angle to the vessel.",
	aorta.SourceSharpness:    "How wide the edge between the vessel and the tissue around it is.",
	aorta.SourceHidden:       "Where nothing parts the vessel from the tissue beside it, its edge is estimated.",
	aorta.SourceCentreline:   "How much the axis of the vessel changes when it is smoothed.",
	aorta.SourceSpread:       "How far the diameters lie from the line fitted to them.",
	aorta.SourceEnds:         "Where the measured part begins and ends.",
	aorta.SourceReference:    "The error of the diameter of the vessel above and below.",
	aorta.SourceMatching:     "How exactly the places of the two scans were matched.",
}

// dicomTextTerms are the terms of dicomReportTerms as the text uses them.
var dicomTextTerms = map[string]dicomReportExplanation{
	"uncertainty": {"+/-", "The true value is expected within this distance from the measured one. The sources of the error stand behind it; they add by their squares."},
	"ci95":        {"95 % confidence interval", ""}, "beyondMeasurementError": {"larger than the error", "A difference larger than its measurement error. A smaller one says nothing."},
	"perYear": {"per year", ""}, "slopePerYear": {"trend", ""}, "confidence": {"confidence", ""},
	"expectedFalseMarkRate": {"expected rate of false marks", "Part of comparable places that would be marked in the same way, and the highest rate that fits the count."},
	"percentile":            {"percentile", ""}, "referenceSize": {"cubes compared with", ""},
	"classification": {"at this date", "Found: the focus is there. Not found, but its place is denser than the tissue around it: something may have been left or have begun. " +
		"Not found: its place is like the tissue around it. Cannot be told: the scan does not allow it."},
}

// dicomTextCodes are the words for the other codes in the text.
var dicomTextCodes = map[string]string{
	dicomClassDetected: "found", review.StateRaised: "not found, but its place is denser than the tissue around it", review.StateNotRaised: "not found",
	review.StateNotAssessable: "cannot be told",

	"denseFocus": "dense focus", "densityArea": "area of another density", "unusualRegion": "region unlike what it was compared with", "liverDensity": "density of the liver",
	"denseMinHu": "the limit for a dense focus,", "minZ": "the limit,",
	dicomMaskGrown: "grown from a marked place", dicomMaskImported: "imported", "locate": "found by the server",
	noveltySelf: "the same organ", noveltyPrior: "earlier scans", noveltyContralateral: "the other side", noveltyReference: "scans of others",
	noveltyFilterNone: "no filter", noveltyFilterBoth: "only the same sex and age band",
	dicomOutdatedMask: "the outline of the organ", dicomOutdatedScan: "there is a later scan", dicomOutdatedEvents: "the clinical events",
}

// dicomOutlineSources are the words for who made an outline, and dicomOutlineStates
// those for what a clinician said about it.
var (
	dicomOutlineSources = map[string]string{
		dicomSourceBuiltin: "found by the server", dicomSourceSegmenter: "outlined by a segmentation model",
		dicomSourceSeeds: "grown from given voxels", dicomSourceImported: "imported outline",
	}
	dicomOutlineStates = map[string]string{
		dicomReviewCandidate: "not checked", "confirmed": "confirmed by a clinician", dicomReviewRejected: "rejected by a clinician",
	}
)

func outlineWords(source string, model *segmenter.Model) string {
	words := cmp.Or(dicomOutlineSources[source], textCode(source))
	if model != nil {
		words += ", " + strings.TrimSpace(model.ID+" "+model.Version)
	}
	return words
}

func textCode(code string) string { return labelled(dicomTextCodes, code) }

func textCodes(codes []string) string {
	words := make([]string, len(codes))
	for i, code := range codes {
		words[i] = textCode(code)
	}
	return strings.Join(words, ", ")
}

// counted is a number of things: 1 date, 3 dates.
func counted(n int, thing string) string {
	if n != 1 {
		thing += "s"
	}
	return strconv.Itoa(n) + " " + thing
}

// fewDates says why no line was fitted.
func fewDates(n int) string {
	there := "are"
	if n == 1 {
		there = "is"
	}
	return "A trend needs values from at least " + counted(stats.LeastTrend, "date") + "; there " + there + " " + strconv.Itoa(n) + "."
}

// measureNames are the words for a list of names of measures.
func measureNames(names []string) string {
	words := make([]string, len(names))
	for i, name := range names {
		words[i] = labelled(dicomReportLabels, name)
	}
	return strings.Join(words, ", ")
}

// glossary explains the words of the text so far: the terms of the report, then the
// sources of its errors. A term the text does not use is left out.
func (w *reportText) glossary(r *dicomReport) {
	body := w.String()
	explain := func(words, name, meaning string) {
		if strings.Contains(body, words) {
			w.line(1, "%s [%s]: %s", words, name, meaning)
		}
	}
	w.line(0, "\nGlossary. The name of the field in the JSON form is in brackets.")
	for _, g := range r.Glossary {
		words, meaning := labelled(dicomReportLabels, g.Term), g.Meaning
		if term, known := dicomTextTerms[g.Term]; known {
			words, meaning = term.Term, cmp.Or(term.Meaning, g.Meaning)
		}
		if unit := dicomReportCatalog[g.Term].unit; unit != "" {
			meaning += " In " + unit + "."
		}
		explain(words, g.Term, meaning)
	}
	explain(dicomUpTo, "uncertainty", "The error of the value reaches below 0, which this quantity cannot. The true value is expected between 0 and the number given.")
	for _, source := range slices.Sorted(maps.Keys(dicomErrorLabels)) {
		explain(dicomErrorLabels[source], source, dicomErrorMeanings[source])
	}
}

package main

import "math"

// The rule for the facts about a patient in a de-identified answer: the sex stays,
// the age is a band of five years (dicomBandOf), and a height, a weight and a waist
// are rounded to steps that many people share. Every de-identified answer takes its
// sizes through coarseSize.

// dicomCoarseSteps are those steps, in the unit of the fact.
var dicomCoarseSteps = map[string]float64{dicomMetaPatientHeight: 0.05, dicomMetaPatientWeight: 5, dicomFactWaist: 5}

// coarseSize rounds a size. Anything else, and nil, come back as they are.
func coarseSize(name string, v *float64) *float64 {
	step := dicomCoarseSteps[name]
	if v == nil || step == 0 {
		return v
	}
	return new(roundTo(max(math.Round(*v/step), 1)*step, 2)) // a small child is not given a weight of 0
}

// deidentify takes out of a fact what is a date and rounds a size.
func (v *dicomFactValue) deidentify() {
	v.Date, v.Year, v.Value = "", nil, coarseSize(v.Fact, v.Value)
}

func (f *dicomUsedFact) deidentify() {
	f.dicomFactValue.deidentify()
	if f.StatedInFiles != nil {
		f.StatedInFiles.Value = coarseSize(f.Fact, f.StatedInFiles.Value)
	}
}

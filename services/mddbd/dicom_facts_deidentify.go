package main

import (
	"math"
	"slices"
)

// The rule for the facts about a patient in a de-identified answer: the sex stays,
// the age is a band of five years (dicomBandOf), and a height, a weight and a waist
// are rounded to steps that many people share. Every de-identified answer takes its
// sizes through coarseSize. What is calculated from sizes is calculated from the
// rounded ones, so that the exact ones cannot be worked out from it.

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

// deidentifyDerived takes the dates out of a list, and the age, which is given as a
// band instead, and calculates the values again from the rounded sizes.
func deidentifyDerived(values []dicomDerived) []dicomDerived {
	values = slices.DeleteFunc(values, func(v dicomDerived) bool { return v.Name == dicomDerivedAge })
	for i := range values {
		values[i].coarsen()
	}
	return values
}

func (d *dicomDerived) coarsen() {
	kind := &dicomDerivedKinds[slices.IndexFunc(dicomDerivedKinds, func(k dicomDerivedKind) bool { return k.name == d.Name })]
	sizes := map[string]float64{}
	var from *dicomDerivedInput
	for i := range d.Inputs {
		in := &d.Inputs[i]
		if in.Date = ""; in.Kind == dicomInputMeasured {
			from = in
			continue
		}
		in.Value = *coarseSize(in.Name, &in.Value)
		sizes[in.Name] = in.Value
	}
	by := kind.of(sizes[dicomMetaPatientHeight], sizes[dicomMetaPatientWeight])
	if from == nil {
		d.Value = twoFigures(by)
		return
	}
	d.Value, d.Uncertainty = twoFigures(from.Value/by), from.Uncertainty.Times(1/by, kind.digits+1)
}

// twoFigures rounds to two significant figures. The rounded sizes allow no more.
func twoFigures(v float64) float64 {
	if v == 0 {
		return 0
	}
	return roundTo(v, 1-int(math.Floor(math.Log10(math.Abs(v)))))
}

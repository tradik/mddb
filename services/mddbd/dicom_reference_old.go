package main

import (
	"slices"
	"strings"

	"mddb/internal/reference"
)

// The warning of a comparison with published values that uses a weight, or the height
// of somebody who still grows, taken too long before or after the scan.

type dicomOldFact struct{ fact, warning string } // fact as package reference names it

// outsideWindow has the facts that were used although they are old.
func (p *dicomPerson) outsideWindow() (out []dicomOldFact) {
	for _, fact := range []string{reference.FactHeight, reference.FactWeight} {
		if f := p.facts[dicomFactOfReference[fact]]; f != nil && f.OutsideWindow {
			out = append(out, dicomOldFact{fact, f.Warning})
		}
	}
	return out
}

// warn marks an assessment that uses an old fact: one that would ask for it, were it
// not known.
func (r *dicomReferences) warn(a *reference.Assessment, scan dicomScanFacts) {
	if len(r.old) == 0 {
		return
	}
	without := r.subject
	for _, old := range r.old {
		if old.fact == reference.FactHeight {
			without.HeightCm = nil
		} else {
			without.WeightKg = nil
		}
	}
	needed := reference.Needed([]reference.Measurement{a.Measurement}, without, r.options(scan))
	var warnings []string
	for _, old := range r.old {
		if slices.ContainsFunc(needed, func(n reference.Need) bool { return n.Fact == old.fact }) {
			warnings = append(warnings, old.warning)
		}
	}
	a.OutsideWindow, a.Warning = len(warnings) > 0, strings.Join(warnings, " ")
}

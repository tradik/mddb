package main

import (
	"fmt"
	"slices"
	"strings"

	"mddb/internal/storage"
)

// The part of a report about the patient: the facts that hold at the study, and
// what they say together with the measurements.

type dicomReportPatient struct {
	Facts   []dicomUsedFact    `json:"facts"`
	Derived []dicomDerived     `json:"derived"`
	Missing []dicomLackingFact `json:"missing,omitempty"`
}

// dicomLackingFact is a fact nobody entered and the files do not state, with the
// values it would give. The limits of the report say the same in a sentence.
type dicomLackingFact struct {
	Fact   string   `json:"fact"`
	Values []string `json:"values"`
}

// addPatient fills in the facts and derives from the measurements so far.
func (s *Server) addPatient(collection string, r *dicomReport, study *storage.Doc) error {
	p, err := s.personOfStudy(collection, study)
	if err != nil {
		return err
	}
	r.Study.PatientAgeBand = p.ageBand
	r.Study.PatientWeightKg, r.Study.PatientHeightM = p.number(dicomMetaPatientWeight), p.number(dicomMetaPatientHeight)
	if sex := p.facts[dicomMetaPatientSex]; sex != nil {
		r.Study.PatientSex = sex.Answer
	}
	var measured []dicomMeasuredInput
	for i := range r.Organs {
		o := &r.Organs[i]
		if v := o.value("volumeMl"); v != nil && !o.Incomplete {
			m := *v
			m.At = o.Organ
			measured = append(measured, dicomMeasuredInput{dicomReportMeasure: m})
		}
	}
	for _, section := range r.analyses() {
		measured = append(measured, measuredIn(section)...)
	}
	values, missing := p.derive(measured)
	r.Patient = &dicomReportPatient{Facts: p.used(), Derived: values}
	for i := range dicomFactKinds {
		if names := missing[dicomFactKinds[i].Fact]; names != nil {
			r.Patient.Missing = append(r.Patient.Missing, dicomLackingFact{dicomFactKinds[i].Fact, names})
		}
	}
	r.Limits = slices.Concat(r.Limits, p.warnings(), missingFacts(missing))
	return nil
}

// measures are the derived values as the glossary takes them.
func (p *dicomReportPatient) measures() (out []dicomReportMeasure) {
	if p == nil {
		return nil
	}
	for i := range p.Derived {
		out = append(out, p.Derived[i].measure())
	}
	return out
}

func (d *dicomDerived) measure() dicomReportMeasure {
	return dicomReportMeasure{Name: d.Name, At: d.At, Value: d.Value, Unit: d.Unit, Uncertainty: d.Uncertainty}
}

// deidentify leaves out dates and the year of birth. The age band of the study is
// there in its place.
func (p *dicomReportPatient) deidentify() {
	if p == nil {
		return
	}
	p.Facts = slices.DeleteFunc(p.Facts, func(f dicomUsedFact) bool { return f.Fact == dicomFactBirthYear })
	for i := range p.Facts {
		p.Facts[i].deidentify()
	}
	p.Derived = deidentifyDerived(p.Derived)
}

// withoutPatient leaves out what clinicians entered: notes, results and facts, with
// the values that give the facts away and what the limits and the glossary say
// about them.
func (r *dicomReport) withoutPatient() {
	r.Entered = nil
	if r.Patient == nil {
		return
	}
	about := r.Patient.Facts
	r.Patient = nil
	r.Limits = slices.DeleteFunc(r.Limits, func(l string) bool {
		return strings.HasPrefix(l, dicomLimitNoFact) || slices.ContainsFunc(about, func(f dicomUsedFact) bool { return f.Warning == l })
	})
	r.explainTerms()
}

func (v *dicomStatedValue) words(unit string) string {
	if v.Value != nil {
		return strings.TrimSpace(dicomNumber(*v.Value) + " " + unit)
	}
	return v.Answer
}

func (f *dicomUsedFact) words() string {
	question := dicomFactKindOf(f.Fact).Question
	if !strings.HasSuffix(question, "?") {
		question += ":"
	}
	text := question + " " + (&dicomStatedValue{f.Value, f.Answer}).words(f.Unit)
	if f.Year != nil {
		text += fmt.Sprintf(", %d", *f.Year)
	}
	text += ", from " + map[string]string{dicomSourceClinician: "a clinician", dicomSourceDicom: "the files"}[f.Source]
	if days := f.MeasuredDaysFromStudy; days != nil && *days != 0 {
		text += fmt.Sprintf(", taken %+d days from the study", *days)
	}
	if f.OutsideWindow {
		text += ", too far from it to rely on"
	}
	if f.StatedInFiles != nil {
		text += "; the files state " + f.StatedInFiles.words(f.Unit)
	}
	return text
}

func (d *dicomDerived) words() string {
	m := d.measure()
	text := joinWords(d.At, measureWords(&m))
	if d.LowerBound {
		text += ", at least"
	}
	var from []string
	for _, in := range d.Inputs {
		name := labelled(dicomReportLabels, in.Name)
		if kind := dicomFactKindOf(in.Name); kind != nil {
			name = strings.ToLower(kind.Question)
		}
		from = append(from, fmt.Sprintf("%s %s (%s)", name, strings.TrimSpace(dicomNumber(in.Value)+" "+in.Unit), in.Kind))
	}
	return text + "; " + d.Formula + ", from " + strings.Join(from, " and ")
}

func (w *reportText) patient(p *dicomReportPatient) {
	if p == nil || len(p.Facts)+len(p.Derived)+len(p.Missing) == 0 {
		return
	}
	w.line(0, "\nPatient")
	if len(p.Facts) > 0 {
		w.line(1, "stated and not measured:")
	}
	for i := range p.Facts {
		w.line(2, "%s", p.Facts[i].words())
	}
	if len(p.Derived) > 0 {
		w.line(1, "calculated from these facts and the measurements:")
	}
	for i := range p.Derived {
		w.line(2, "%s", p.Derived[i].words())
	}
	if len(p.Missing) > 0 {
		w.line(1, "not calculated, because a fact is missing:")
	}
	for i := range p.Missing {
		w.line(2, "without the %s: %s", strings.ToLower(dicomFactKindOf(p.Missing[i].Fact).Question), measureNames(p.Missing[i].Values))
	}
}

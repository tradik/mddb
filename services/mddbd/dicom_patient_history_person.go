package main

import "slices"

// The part of a patient's history about the patient: the facts with their
// sources, and what they say together with the measurements of each study.

type dicomHistoryPatient struct {
	Facts   []dicomHistoryFact   `json:"facts"`
	Studies []dicomHistoryPerson `json:"studies"`
}

type dicomHistoryFact struct {
	dicomFactValue

	Unit   string `json:"unit,omitempty"`
	Source string `json:"source"`
	// StudyRef is the study whose files state it.
	StudyRef      string `json:"studyRef,omitempty"`
	DaysFromFirst *int   `json:"daysFromFirst,omitempty"`
	Key           string `json:"key,omitempty"`
	CreatedBy     string `json:"createdBy,omitempty"`
	ChangedBy     string `json:"changedBy,omitempty"`
}

// dicomHistoryPerson is the patient at a study.
type dicomHistoryPerson struct {
	dicomHistoryAt

	PatientAgeBand string         `json:"patientAgeBand,omitempty"`
	Derived        []dicomDerived `json:"derived"`
	// MissingFacts are those that a value could not be calculated without.
	MissingFacts []string `json:"missingFacts,omitempty"`
}

// addPatient comes after the studies and the organs, whose measurements it uses.
func (b *dicomHistoryBuilder) addPatient() {
	patient := &dicomHistoryPatient{Facts: []dicomHistoryFact{}, Studies: []dicomHistoryPerson{}}
	for i := range b.facts {
		f := &b.facts[i]
		out := dicomHistoryFact{
			dicomFactValue: f.dicomFactValue, Source: f.Source, StudyRef: b.refOf(f.StudyKey), Key: f.Key, CreatedBy: f.CreatedBy, ChangedBy: f.ChangedBy,
		}
		if kind := dicomFactKindOf(f.Fact); kind != nil {
			out.Unit = kind.Unit
		}
		patient.Facts = append(patient.Facts, out)
	}
	for i := range b.timeline.Studies {
		study := &b.timeline.Studies[i]
		measured := b.measured[i]
		for j := range b.out.Organs {
			o := &b.out.Organs[j]
			if d := &o.Dates[i]; d.State == dicomStateMeasured && d.VolumeMl != nil && !d.Incomplete {
				m := newMeasure("volumeMl", *d.VolumeMl, d.Uncertainty["volumeMl"])
				m.At = o.Organ
				measured = append(measured, dicomMeasuredInput{dicomReportMeasure: m})
			}
		}
		p := personAt(b.facts, study.Key, study.StudyDate)
		at := dicomHistoryPerson{dicomHistoryAt: b.at(i), PatientAgeBand: p.ageBand}
		var missing map[string][]string
		at.Derived, missing = p.derive(measured)
		for k := range dicomFactKinds {
			if fact := dicomFactKinds[k].Fact; missing[fact] != nil {
				at.MissingFacts = append(at.MissingFacts, fact)
			}
		}
		patient.Studies = append(patient.Studies, at)
	}
	b.out.Patient = patient
}

// measure keeps what an analysis measured in a study. Of two series that were
// measured the first one counts.
func (b *dicomHistoryBuilder) measure(seriesKey string, section *dicomReportSection) {
	i := b.studyOf[seriesKey]
	for _, m := range measuredIn(section) {
		if !slices.ContainsFunc(b.measured[i], func(have dicomMeasuredInput) bool { return have.Name == m.Name }) {
			b.measured[i] = append(b.measured[i], m)
		}
	}
}

// countDays adds the days from the first entry of the history.
func (p *dicomHistoryPatient) countDays(first string) {
	for i := range p.Facts {
		p.Facts[i].DaysFromFirst = daysBetween(first, p.Facts[i].Date)
	}
	for i := range p.Studies {
		p.Studies[i].DaysFromFirst = daysBetween(first, p.Studies[i].StudyDate)
	}
}

func (p *dicomHistoryPatient) deidentify() {
	p.Facts = slices.DeleteFunc(p.Facts, func(f dicomHistoryFact) bool { return f.Fact == dicomFactBirthYear })
	for i := range p.Facts {
		f := &p.Facts[i]
		f.deidentify()
		f.Key, f.CreatedBy, f.ChangedBy = "", "", ""
	}
	for i := range p.Studies {
		p.Studies[i].StudyDate = ""
		p.Studies[i].Derived = deidentifyDerived(p.Studies[i].Derived)
	}
}

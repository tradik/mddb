package main

import json "mddb/internal/jsonx"

// The report without what says who the patient is.

// deidentified returns a copy without keys, subject and dates. A date inside a
// sentence becomes the time before the study. meta is that of the study.
func (r *dicomReport) deidentified(meta map[string][]string) *dicomReport {
	data, _ := json.Marshal(r) // numbers and strings: always encodes
	out := &dicomReport{}
	// Every text goes through this, also one that a later version adds.
	_ = json.Unmarshal([]byte(withoutDates(string(data), r.Study.StudyDate)), out)
	out.Deidentified, out.GeneratedAt = true, ""
	out.Study.Key, out.Study.SubjectID, out.Study.StudyDate = "", "", ""
	out.Study.PatientWeightKg = coarseSize(dicomMetaPatientWeight, out.Study.PatientWeightKg)
	out.Study.PatientHeightM = coarseSize(dicomMetaPatientHeight, out.Study.PatientHeightM)
	// These come from the files as they are.
	for _, text := range []*string{&out.Study.Modality, &out.Study.BodyPart} {
		dropIdentifying(text, meta)
	}
	for i := range out.Series {
		out.Series[i].Key = ""
		dropIdentifying(&out.Series[i].Kernel, meta)
	}
	for i := range out.Organs {
		out.Organs[i].deidentify()
	}
	for _, section := range out.analyses() {
		section.deidentify()
	}
	out.deidentifyHypotheses()
	for i := range out.StoneFacts {
		out.StoneFacts[i].History.deidentify()
	}
	out.deidentifyEntered()
	out.Patient.deidentify()
	for _, list := range out.Findings.lists() {
		for i := range *list {
			f := &(*list)[i]
			f.DecidedAt, f.DecidedBy, f.DecisionKey = "", "", ""
			if f.OverTime != nil {
				f.OverTime.dropDates()
			}
		}
	}
	return out
}

func (o *dicomReportOrgan) deidentify() {
	o.MaskKey = ""
	for i := range o.OtherOutlines {
		other := &o.OtherOutlines[i]
		other.MaskKey, other.Label, other.CurrentSince = "", "", "" // the label is what somebody typed
	}
	o.OverTime.dropDates()
}

func (s *dicomReportSection) deidentify() {
	for i := range s.Decisions {
		d := &s.Decisions[i]
		d.DecidedAt, d.DecidedBy, d.DecisionKey = "", "", ""
	}
	if s.OverTime != nil {
		s.OverTime.dropDates()
	}
}

func dropIdentifying(text *string, meta map[string][]string) {
	if identifiesPatient(*text, meta) {
		*text = ""
	}
}

func (t *dicomReportTime) dropDates() {
	for i := range t.Dates {
		t.Dates[i].StudyDate, t.Dates[i].SeriesKey = "", ""
	}
	for i := range t.Changes {
		t.Changes[i].FromDate, t.Changes[i].ToDate = "", ""
	}
}

// withoutPerson leaves out the facts about the patient as well.
func (r *dicomReport) withoutPerson() {
	r.Study.PatientSex, r.Study.PatientAgeBand, r.Study.PatientWeightKg, r.Study.PatientHeightM = "", "", nil, nil
	r.withoutPatient()
	for _, list := range r.Findings.lists() {
		for i := range *list {
			(*list)[i].DecidedBy = ""
		}
	}
	for _, section := range r.analyses() {
		for i := range section.Decisions {
			section.Decisions[i].DecidedBy = ""
		}
	}
}

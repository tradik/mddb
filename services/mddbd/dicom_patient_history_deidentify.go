package main

import (
	"slices"

	"mddb/internal/storage"
)

// The history without what says who the patient is: no subject, keys, dates,
// names of users or typed text. What stays of an event are its kind and the values
// picked from lists, and numbers.

// deidentify changes h. studies are the documents of the subject.
func (h *dicomPatientHistory) deidentify(studies []storage.Doc) {
	h.Deidentified, h.Collection, h.SubjectID = true, "", ""
	// Modality and body part come from the files as they are.
	drop := func(text *string) {
		for i := range studies {
			dropIdentifying(text, studies[i].Meta)
		}
	}
	for i := range h.Entries {
		h.Entries[i].deidentify(drop)
	}
	h.withoutPeople()
	h.Patient.deidentify()
	for i := range h.Organs {
		for j := range h.Organs[i].Dates {
			h.Organs[i].Dates[j].StudyDate, h.Organs[i].Dates[j].MaskKey = "", ""
		}
	}
	for i := range h.Findings {
		h.Findings[i].MaskKeys = nil
		for j := range h.Findings[i].Dates {
			h.Findings[i].Dates[j].StudyDate, h.Findings[i].Dates[j].SeriesKey = "", ""
		}
	}
}

// deidentify takes the date and the keys out of an entry. drop clears a text from the
// files that names the patient.
func (e *dicomHistoryEntry) deidentify(drop func(text *string)) {
	e.Date = ""
	if v := e.Study; v != nil {
		v.Key = ""
		drop(&v.Modality)
		drop(&v.BodyPart)
		for j := range v.Series {
			v.Series[j].Key = ""
			drop(&v.Series[j].Modality)
			drop(&v.Series[j].BodyPart)
		}
	}
	if v := e.Event; v != nil {
		v.Key, v.Finding = "", ""
	}
	if v := e.Decision; v != nil {
		v.Key = ""
	}
	if v := e.Conclusion; v != nil {
		v.Key = ""
	}
	if v := e.Explanation; v != nil {
		v.Key = ""
	}
	if v := e.Calculation; v != nil {
		v.Key = ""
	}
}

// withoutTypedText leaves out what somebody typed, which may name a person.
func (h *dicomPatientHistory) withoutTypedText() {
	for i := range h.Entries {
		if v := h.Entries[i].Event; v != nil {
			v.Note, v.Conclusion, v.Attachments = "", "", nil // a file name is typed too
			for j := range v.Items {
				v.Items[j].withoutTypedText()
			}
		}
	}
}

// withoutPatient leaves out the facts about the patient, and what other
// examinations and notes say.
func (h *dicomPatientHistory) withoutPatient() {
	h.Patient = nil
	h.Entries = slices.DeleteFunc(h.Entries, func(e dicomHistoryEntry) bool { return e.Event != nil && aboutResults(e.Event.Kind) })
	for i := range h.Entries {
		if e := &h.Entries[i]; i == 0 {
			e.DaysSincePrevious = nil
		} else if before := h.Entries[i-1].DaysFromFirst; before != nil && e.DaysFromFirst != nil {
			e.DaysSincePrevious = new(*e.DaysFromFirst - *before)
		}
	}
}

func aboutResults(kind string) bool {
	return kind == dicomEventNote || kind == dicomEventResult || kind == dicomEventLaboratory
}

// withoutPeople leaves out typed text and users.
func (h *dicomPatientHistory) withoutPeople() {
	h.withoutTypedText()
	for i := range h.Entries {
		e := &h.Entries[i]
		if v := e.Event; v != nil {
			v.CreatedBy = ""
		}
		if v := e.Decision; v != nil {
			v.DecidedBy = ""
		}
		if v := e.Explanation; v != nil {
			v.ApprovedBy = ""
		}
		if v := e.Calculation; v != nil {
			v.CreatedBy = ""
		}
	}
}

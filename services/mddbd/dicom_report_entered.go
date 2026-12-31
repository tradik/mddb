package main

import (
	"errors"
	"slices"
	"strings"

	"mddb/internal/register"
)

// What clinicians entered about the study of a report, or about something it
// lists: notes and the results of other examinations. The report shows them beside
// its own measurements and draws nothing from them. The rest of the patient's
// history is on the card (dicom_card.go).

type dicomReportEntry struct {
	// Kind is note, result or laboratory.
	Kind string `json:"kind"`
	// Finding is the ID of a finding in the report, Organ an organ of the report.
	Finding string `json:"finding,omitempty"`
	Organ   string `json:"organ,omitempty"`
	// Key, Date, EnteredBy, Note and Conclusion are absent from a de-identified
	// report.
	Key  string `json:"key,omitempty"`
	Date string `json:"date,omitempty"`
	// DaysFromStudy is below 0 for an entry about a time before the scan.
	DaysFromStudy *int              `json:"daysFromStudy,omitempty"`
	Examination   string            `json:"examination,omitempty"`
	Items         []dicomResultItem `json:"items,omitempty"`
	Conclusion    string            `json:"conclusion,omitempty"`
	Note          string            `json:"note,omitempty"`
	EnteredBy     string            `json:"enteredBy,omitempty"`
	// AttachmentCount is how many files were added to it; the events name them.
	AttachmentCount int `json:"attachmentCount,omitempty"`
}

// addEntered comes after the organs and the findings, which it refers to.
func (s *Server) addEntered(collection string, r *dicomReport) error {
	if r.Study.SubjectID == "" {
		return nil
	}
	events, err := s.eventsOf(collection, r.Study.SubjectID)
	if err != nil {
		return err
	}
	for i := range events {
		v := &events[i]
		if !aboutResults(v.Kind) {
			continue
		}
		e := dicomReportEntry{
			Kind: v.Kind, Organ: r.organNamed(v.Organ, v.Side), Key: v.Key, Date: v.Date, DaysFromStudy: daysBetween(r.Study.StudyDate, v.firstDay()),
			Items: v.Items, Conclusion: v.Conclusion, Note: v.Note, EnteredBy: v.CreatedBy, AttachmentCount: len(v.Attachments),
		}
		if v.Finding != "" {
			if e.Finding, err = s.reportedFinding(collection, r, v.Finding); err != nil {
				return err
			}
		}
		if v.Study != r.Study.Key && e.Finding == "" && e.Organ == "" {
			continue
		}
		if v.Kind != dicomEventNote {
			e.Examination = examinationOf(v.Kind, v.Examination, v.Test)
		}
		if v.Test != "" {
			e.Items = []dicomResultItem{{Name: v.Test, Value: v.Value, Unit: v.Unit}}
		}
		r.Entered = append(r.Entered, e)
	}
	return nil
}

// organNamed is an organ the report has, empty for another.
func (r *dicomReport) organNamed(organ, side string) string {
	name := dicomReportOrgans[organ]
	if organ == "kidney" && (side == dicomSideLeft || side == dicomSideRight) {
		name = side + " kidney"
	}
	if name == "" || !slices.ContainsFunc(r.Organs, func(o dicomReportOrgan) bool { return o.Organ == name }) {
		return ""
	}
	return name
}

// reportedFinding is the ID of the finding with a decision, or of the focus stored
// as a mask, under key.
func (s *Server) reportedFinding(collection string, r *dicomReport, key string) (string, error) {
	doc, err := s.loadDocByRef(collection, key, dicomDocumentLang)
	if errors.Is(err, errDocNotFound) {
		return "", nil // deleted meanwhile
	}
	if err != nil {
		return "", errDicomDocumentRead
	}
	mask := newDicomMaskInfo(doc)
	for _, list := range r.Findings.lists() {
		for i := range *list {
			f := &(*list)[i]
			if f.DecisionKey == key || slices.ContainsFunc(f.seen, func(at dicomFocusSeen) bool { return at.shows(&mask) || at.decidedIn(key) }) {
				return f.ID, nil
			}
		}
	}
	return "", nil
}

// dicomFocusSeen is a dense focus in one of the scans that show it. An entry linked to
// a focus of an earlier study belongs to the same focus in a later report.
type dicomFocusSeen struct {
	seriesKey string
	centre    dicomSeed
	centreMm  register.Vec // in the axes of that scan
}

// seenIn are the scans up to the date of the study.
func (a *dicomReviewAnswer) seenIn(h *dicomFocusHistory) (out []dicomFocusSeen) {
	for i := range h.Dates {
		if d := &h.Dates[i]; d.Focus != nil && d.StudyDate <= a.StudyDate {
			out = append(out, dicomFocusSeen{d.SeriesKey, d.Focus.Centre, d.Focus.CentreMm})
		}
	}
	return out
}

// shows reports whether a mask is that of the focus.
func (at *dicomFocusSeen) shows(mask *dicomMaskInfo) bool {
	return mask.Focus != nil && mask.SeriesKey == at.seriesKey && register.Distance(mask.Focus.CentreMm, at.centreMm) < 1
}

// decidedIn reports whether a key is that of a decision about the focus.
func (at *dicomFocusSeen) decidedIn(key string) bool {
	return strings.HasPrefix(key, at.seriesKey+"/findings/"+decisionFocus) && strings.HasSuffix(key, centrePlace(at.centre))
}

func (r *dicomReport) deidentifyEntered() {
	r.withoutTypedText()
	for i := range r.Entered {
		e := &r.Entered[i]
		e.Key, e.Date, e.EnteredBy = "", "", ""
	}
}

// withoutTypedText leaves out what somebody typed, which may name a person.
func (r *dicomReport) withoutTypedText() {
	for i := range r.Entered {
		e := &r.Entered[i]
		e.Conclusion, e.Note = "", ""
		for j := range e.Items {
			e.Items[j].withoutTypedText()
		}
	}
}

// dicomEnteredWords are the words of the text for kinds and examinations.
var dicomEnteredWords = map[string]string{
	dicomEventNote: "note of a clinician", dicomEventResult: "result of another examination", dicomEventLaboratory: "laboratory value",
	"urine24h": "urine of 24 hours", dicomExaminationStone: "composition of a stone", "xray": "X-ray", "mri": "MRI", "densitometry": "bone densitometry", "ecg": "ECG",
	dicomExaminationOther: "another examination",
}

func (w *reportText) entered(list []dicomReportEntry) {
	if len(list) > 0 {
		w.line(0, "\nEntered by clinicians, for this scan or for something it shows")
	}
	for i := range list {
		e := &list[i]
		w.line(1, "%s", joinWords(labelled(dicomEnteredWords, e.Kind), labelled(dicomEnteredWords, e.Examination)))
		w.field(2, "date", e.Date)
		w.field(2, "finding", e.Finding)
		w.field(2, "organ", e.Organ)
		for j := range e.Items {
			w.line(2, "%s", e.Items[j].words())
		}
		w.field(2, "conclusion", e.Conclusion)
		w.field(2, "note", e.Note)
		if e.AttachmentCount > 0 {
			w.line(2, "attached files: %d", e.AttachmentCount)
		}
	}
}

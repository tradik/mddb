package main

import json "mddb/internal/jsonx"

// What the model gets about a study: its report without anything that says who
// the patient is or when a scan was made. Nothing in it comes from a text
// somebody typed. TestExplainSendsNothingElse checks that, and docs/DICOM.md
// tells what is sent.

// dicomExplainMaxOpen is how many parts of another density, and how many unusual
// ones, are sent for an organ without a decision about them.
const dicomExplainMaxOpen = 5

// forModel is the report as a language model gets it. It leaves out what the
// clinician rejected, and what only an earlier scan shows.
func (r *dicomReport) forModel(meta map[string][]string, estimates bool) *dicomReport {
	out := r.deidentified(meta)
	out.stonesForPatient(estimates) // first: the glossary is made again below
	out.withoutPerson()
	out.Study.BodyPart = "" // anyone who may write can type it
	out.Hypotheses = nil    // for the clinician to weigh, not for the patient
	open, kept := map[string]int{}, []dicomReportFinding{}
	for _, f := range out.Findings.Unconfirmed {
		if f.Kind != "denseFocus" && f.Kind != "liverDensity" {
			of := f.Organ + "/" + f.Kind
			if open[of]++; open[of] > dicomExplainMaxOpen {
				continue
			}
		}
		kept = append(kept, f)
	}
	out.Findings.Unconfirmed = kept
	out.Findings.Rejected, out.Findings.SeenBefore = []dicomReportFinding{}, []dicomReportFinding{}
	return out
}

// message is what the model gets after the instructions.
func (q *dicomExplainRequest) message(report *dicomReport) string {
	level := "Reading level: an adult without medical knowledge."
	if q.ReadingLevel == dicomExplainSimple {
		level = "Reading level: very simple words and short sentences, for a reader who finds reading hard."
	}
	text := "Write in the language with this BCP 47 tag: " + q.Language + "\n" + level + "\n"
	if q.Focus != "" {
		text += "The clinician asks for attention to: " + q.Focus + "\n"
	}
	results, _ := json.Marshal(report) // numbers and strings: always encodes
	return text + "Results of the study as JSON:\n" + string(results)
}

package main

import (
	"strings"
	"testing"
)

func TestDicomFactsShow(t *testing.T) {
	answer := `{"kinds":[{"fact":"patientHeightM","unit":"m"}],"facts":[
		{"source":"clinician","key":"dicom/facts/1","fact":"patientHeightM","date":"2024-05-01","value":1.65,"versions":[{"fact":"patientHeightM","date":"2024-05-01","value":1.6}]},
		{"source":"clinician","fact":"spleenRemoved","answer":"yes","year":2015},
		{"source":"dicom","studyKey":"dicom/1","fact":"patientSex","answer":"F"}]}`
	out, asked, err := getDicom(t, 200, answer, "facts", "show", "-c", "scans", "--subject", "case-17", "--versions")
	want := "patientHeightM\t1.65 m\t2024-05-01\tclinician\tdicom/facts/1\n" +
		"  earlier:\tpatientHeightM\t1.6 m\t2024-05-01\n" +
		"spleenRemoved\tyes\t2015\tclinician\n" +
		"patientSex\tF\tdicom dicom/1\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/facts?collection=scans&history=true&subjectId=case-17" {
		t.Errorf("asked %s", asked)
	}
}

func TestDicomFactsNeeded(t *testing.T) {
	answer := `{"needed":[{"fact":"patientHeightM","question":"Height","unlocks":["bodyMassIndex","muscleIndex"],"studies":[{"key":"dicom/1","studyDate":"2024-01-02"}]},
		{"fact":"diabetes","question":"Is diabetes known?","unlocks":[]}]}`
	out, asked, err := getDicom(t, 200, answer, "facts", "show", "-c", "scans", "--subject", "case-17", "--needed")
	want := "patientHeightM\tHeight\tfor bodyMassIndex, muscleIndex\n" +
		"  no value near the study of 2024-01-02\tdicom/1\n" +
		"diabetes\tIs diabetes known?\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/facts/needed?collection=scans&subjectId=case-17" {
		t.Errorf("asked %s", asked)
	}
}

func TestDicomFactsSet(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"facts":[{"source":"clinician","fact":"patientSex","answer":"F"}]}`, "facts", "set", "-c", "scans", "--subject", "case-17",
		"patientSex=F", "patientBirthYear=1970", "patientHeightM=1.65@2024-05-01", "spleenRemoved=yes@2015")
	if err != nil || !strings.Contains(out, "patientSex") {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/facts/set", `{"collection":"scans","subjectId":"case-17","facts":[{"fact":"patientSex","answer":"F"},
		{"fact":"patientBirthYear","value":1970},{"fact":"patientHeightM","value":1.65,"date":"2024-05-01"},{"fact":"spleenRemoved","answer":"yes","year":2015}]}`)
	for _, wrong := range []string{"patientSex", "=F", "patientSex=", "diabetes=yes@"} {
		if _, _, err := askDicom(t, 200, `{}`, "facts", "set", "-c", "scans", "--subject", "s", wrong); err == nil || !strings.Contains(err.Error(), "is not a fact") {
			t.Errorf("%s: %v", wrong, err)
		}
	}
}

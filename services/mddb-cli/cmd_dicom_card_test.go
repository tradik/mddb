package main

import (
	"strings"
	"testing"
)

func TestDicomResults(t *testing.T) {
	answer := `{"events":[{"key":"dicom/events/1","date":"2024-05-02","kind":"result","examination":"blood","conclusion":"Fine.","items":[
		{"name":"creatinine","value":95.5,"unit":"µmol/L","low":60,"high":90,"flag":"high"},{"name":"smear","text":"normal"}]}]}`
	out, asked, err := getDicom(t, 200, answer, "results", "list", "-c", "scans", "--subject", "case-17")
	if err != nil || out != "dicom/events/1\t2024-05-02\tresult\tblood\tcreatinine 95.5 µmol/L (60..90) high\tsmear normal\tconclusion: Fine.\n" {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/events?collection=scans&kind=result&subjectId=case-17" {
		t.Errorf("asked %s", asked)
	}
	add := []string{"results", "add", "-c", "scans", "--subject", "case-17", "--date", "2024-05-02", "--examination", "blood"}
	_, asked, err = askDicom(t, 201, `{}`, append(add, "--study", "dicom/1", "--conclusion", "Fine.", "--item", "creatinine=95.5 µmol/L,60..90,high", "--item", "a=1,..2", "--item", "smear=no cells seen")...)
	if err != nil {
		t.Error(err)
	}
	wantAsked(t, asked, "/v1/dicom/events/add", `{"collection":"scans","subjectId":"case-17","date":"2024-05-02","kind":"result","examination":"blood","study":"dicom/1","conclusion":"Fine.",
		"items":[{"name":"creatinine","value":95.5,"unit":"µmol/L","low":60,"high":90,"flag":"high"},{"name":"a","value":1,"high":2},{"name":"smear","text":"no cells seen"}]}`)
	for _, wrong := range []string{"a", "=1", "a=", "a=1,odd", "a=1,..", "a=1,x..2"} {
		if _, _, err := askDicom(t, 201, `{}`, append(add, "--item", wrong)...); err == nil || !strings.Contains(err.Error(), "is not an item") {
			t.Errorf("%s: %v", wrong, err)
		}
	}
	if _, asked, err = askDicom(t, 201, `{}`, add...); err != nil || strings.Contains(asked, "items") {
		t.Errorf("%s %v", asked, err)
	}
	if out, _, err = askDicom(t, 200, `{"deleted":"dicom/events/1"}`, "results", "remove", "dicom/events/1", "-c", "scans"); err != nil || out != "removed dicom/events/1\n" {
		t.Errorf("%q %v", out, err)
	}
}

func TestDicomCard(t *testing.T) {
	answer := `{"facts":[{"fact":"patientHeightM","value":1.65,"unit":"m","source":"clinician"}],"flags":[{"fact":"diabetes","answer":"no","source":"clinician"}],
		"studies":[{"type":"study","date":"2024-01-02","study":{"modality":"CT"},"organs":[{"organ":"liver","state":"measured","volumeMl":1500},{"organ":"spleen","state":"notAnalysed"}],
			"findings":[{"ref":"finding1","kind":"denseFocus","organ":"liver","studyDate":"2024-01-02","state":"detected"}],"notes":[{"type":"event","date":"2024-01-03","event":{"kind":"note","note":"after"}}]}],
		"events":[{"type":"event","date":"2024-02","event":{"kind":"shockWave"},"notes":[{"type":"event","daysFromFirst":40,"event":{"kind":"note"}}]}],
		"results":[{"examination":"blood","entries":[{"type":"event","date":"2024-03","event":{"kind":"result"}}],"series":[{"name":"crp","unit":"mg/L","points":[{"date":"2024-03","value":5}]}]}],
		"decisions":[{"type":"decision","date":"2024-04-01","decision":{"status":"confirmed","place":{"analysis":"wall","name":"possibleWallDefect","state":"listed"}}}],"disclaimer":"For a clinician."}`
	out, asked, err := getDicom(t, 200, answer, "card", "-c", "scans", "--subject", "case-17", "--deidentify")
	want := "fact\tpatientHeightM\t1.65 m\tclinician\nfact\tdiabetes\tno\tclinician\n" +
		"2024-01-02\tstudy\tCT\n  organ liver\tmeasured\t1500.0 ml\n  organ spleen\tnotAnalysed\n" +
		"  finding1 denseFocus liver\t2024-01-02\tdetected\n  2024-01-03\tevent\tnote\tnote: after\n" +
		"2024-02\tevent\tshockWave\n  day 40\tevent\tnote\n" +
		"blood\n  2024-03\tevent\tresult\n  over time\tcrp\tmg/L\t2024-03 5\n" +
		"2024-04-01\tdecision\tconfirmed\twall\tpossibleWallDefect\tlisted\nFor a clinician.\n"
	if err != nil || out != want {
		t.Errorf("%q %v", out, err)
	}
	if asked != "GET /v1/dicom/card?collection=scans&deidentify=true&subjectId=case-17" {
		t.Errorf("asked %s", asked)
	}
}

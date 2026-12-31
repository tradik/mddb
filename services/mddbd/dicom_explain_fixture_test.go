package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
	"mddb/internal/phantom"
)

const (
	expStudy = "dicom/" + "2025-07-10"
	expText  = "There is a small stone in your left kidney."
)

// expSecrets are values of the study that must not leave the server.
var expSecrets = []string{"2.25", "2025", "CASE-17", "KOWALSKA", "4711", "1970", "Dr Who", "alice", "docs", "S1", "masks", "/findings/", "NOTE"}

// expReview is the review of the study of expServer, the same in every test.
var expReview []byte

// expServer has a subject with two dates of a left kidney, with a stone that
// grew and another focus at the later date, a study document that names the
// patient, and the model.
func expServer(t *testing.T) (*Server, *dscModel, *dicomReviewAnswer) {
	t.Helper()
	s, m := dscServer(t)
	if err := s.deleteDocumentInternal("docs", serKey, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 2))
	mask := revStore(t, s, regLater, revSecond, phantom.Plain(), -90, [3]float64{}, revBall(60, -20, -72, 3), revBall(82, -20, -40, 3))
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", map[string][]string{
		metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyUID: {"2.25.5"}, dicomMetaStudyDate: {revSecond},
		dicomMetaPatientName: {"Anna KOWALSKA"}, dicomMetaPatientID: {"4711"}, dicomMetaPatientBirthDate: {"1970-01-02"}, "institution": {"Dr Who"},
	})
	if expReview == nil {
		expReview, _ = json.Marshal(revAsk(t, s, regLater, mask, ""))
	}
	answer := &dicomReviewAnswer{}
	if err := json.Unmarshal(expReview, answer); err != nil {
		t.Fatal(err)
	}
	if len(answer.DenseFoci) != 2 {
		t.Fatalf("%+v", answer.DenseFoci)
	}
	m.answer = dscAnswer(expText)
	return s, m, answer
}

func dscAnswer(text string) string {
	data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": text}}}})
	return string(data)
}

// expDecide stores what a clinician decided, as the viewer does.
func expDecide(t *testing.T, s *Server, name, status string) string {
	t.Helper()
	key := regLater + "/findings/" + name
	addTestDoc(t, s, "docs", key, dicomDocumentLang, "NOTE by Dr Who", map[string][]string{
		metaKind: {dicomKindFinding}, metaParent: {regLater}, dicomMetaSubjectID: {"S1"}, dicomMetaReviewStatus: {status},
	})
	return key
}

func expCall(t *testing.T, s *Server, fields string) *httptest.ResponseRecorder {
	t.Helper()
	return mskCall(t, s, "/v1/dicom/explain", "application/json", `{"collection":"docs","key":"`+expStudy+`"`+fields+`}`)
}

func expMade(t *testing.T, s *Server, fields string) *dicomExplainResponse {
	t.Helper()
	return mskDecode[*dicomExplainResponse](t, expCall(t, s, fields), http.StatusOK)
}

// expFacts are the results in the last request to the model, and its two texts.
func expFacts(t *testing.T, m *dscModel) (facts dicomReport, instructions, message string) {
	t.Helper()
	var sent struct {
		Messages []struct{ Content json.RawMessage }
	}
	var parts []struct{ Type, Text string }
	body := m.bodies[len(m.bodies)-1]
	if json.Unmarshal([]byte(body), &sent) != nil || json.Unmarshal(sent.Messages[0].Content, &instructions) != nil ||
		json.Unmarshal(sent.Messages[1].Content, &parts) != nil || len(parts) != 1 {
		t.Fatalf("%s", body)
	}
	message = parts[0].Text
	_, results, _ := strings.Cut(message, "Results of the study as JSON:\n")
	if err := json.Unmarshal([]byte(results), &facts); err != nil {
		t.Fatalf("%v: %s", err, message)
	}
	return facts, instructions, message
}

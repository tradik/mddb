package main

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/locate"
	"mddb/internal/phantom"
	"mddb/internal/segmenter"
	"mddb/internal/segmenter/fakeservice"
)

// smtOrgans lets the model outline organs of a phantom exactly as the server
// does, which finds them first. It returns their masks.
func smtOrgans(t *testing.T, s *Server, m *fakeservice.Service, key string, organs ...locate.Organ) map[locate.Organ]string {
	t.Helper()
	keys := map[locate.Organ]string{}
	var own []*dicomMask
	m.Table = nil
	for i, organ := range organs {
		keys[organ] = phaOrgan(t, s, key, organ).Key
		mask, err := s.loadDicomMask(t.Context(), "docs", keys[organ])
		if err != nil {
			t.Fatal(err)
		}
		own = append(own, mask)
		m.Table = append(m.Table, segmenter.Structure{Label: uint8(i + 1), Name: string(organ), Confidence: new(0.9)}) // #nosec G115 -- a few organs
	}
	m.Label = func(slice, row, column int, _ int16) uint8 {
		for i, mask := range own {
			if mask.Mask.At(slice, row, column) {
				return uint8(i + 1) // #nosec G115 -- as above
			}
		}
		return 0
	}
	return keys
}

// smtPhantom is a server with a scan of S1 and a model for it.
func smtPhantom(t *testing.T) (*Server, *fakeservice.Service) {
	t.Helper()
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	return s, smtConnect(t, s)
}

func smtModelMask(t *testing.T, s *Server, key string) string {
	t.Helper()
	job := smtRun(t, s, `"key":"`+key+`"`)
	if job.State != dicomJobDone || len(job.Series[0].Masks) == 0 {
		t.Fatalf("%+v", job)
	}
	return job.Series[0].Masks[0].Key
}

// smtCurrent is the key of the current outline of the liver.
func smtCurrent(t *testing.T, s *Server) string {
	t.Helper()
	masks, err := s.currentMasksOf("docs", serKey)
	if err != nil || len(masks) != 1 {
		t.Fatalf("%v %+v", err, masks)
	}
	return masks[0].Key
}

func smtChoose(t *testing.T, s *Server, key string) *dicomMaskCurrentAnswer {
	t.Helper()
	return mskDecode[*dicomMaskCurrentAnswer](t, mskCall(t, s, "/v1/dicom/mask/current", "application/json", `{"collection":"docs","mask":"`+key+`"}`), http.StatusOK)
}

// Every rule in its turn, on one liver with up to four outlines.
func TestCurrentOutline(t *testing.T) {
	s, m := smtPhantom(t)
	own := smtOrgans(t, s, m, serKey, locate.Liver)[locate.Liver]
	first := smtModelMask(t, s, serKey)
	if got := smtCurrent(t, s); got != own {
		t.Errorf("%s: the server's comes before a model's", got)
	}
	m.Model.Version = "2"
	second := smtModelMask(t, s, serKey)
	if first == second {
		t.Fatal("a version replaced another one")
	}
	answer := smtChoose(t, s, first)
	if answer.Organ != "liver" || answer.SeriesKey != serKey || len(answer.Outlines) != 3 || !answer.Outlines[0].Current || answer.Outlines[0].MaskKey != first ||
		answer.Outlines[0].Model.Version != "1" || answer.Outlines[0].CurrentSince == "" || answer.Outlines[1].Current || answer.Outlines[1].Source != dicomSourceBuiltin || answer.Outlines[2].MaskKey != second {
		t.Errorf("%+v", answer)
	}
	if got := smtCurrent(t, s); got != first {
		t.Errorf("%s was not chosen", got)
	}
	smtChoose(t, s, own)
	if got := smtCurrent(t, s); got != own {
		t.Errorf("%s: the last choice counts", got)
	}
	// Outlining again keeps the choice, and the result of a model does not
	// overwrite a mask a person decided about.
	phaOrgan(t, s, serKey, locate.Liver)
	if got := smtCurrent(t, s); got != own {
		t.Errorf("%s: the choice was lost", got)
	}
	m.Model.Version = "1"
	job := smtRun(t, s, smtSeries)
	if series := job.Series[0]; job.State != dicomJobDone || len(series.Masks) != 0 || len(series.NotStored) != 1 || series.NotStored[0].Reason != "decided" {
		t.Errorf("%+v", job)
	}
	// A rejected one is out, whatever else holds.
	smtMeta(t, s, own, map[string]string{dicomMetaReviewStatus: dicomReviewRejected})
	if got := smtCurrent(t, s); got != first {
		t.Errorf("%s: the one chosen before is next", got)
	}
	smtMeta(t, s, first, map[string]string{dicomMetaReviewStatus: dicomReviewRejected})
	if got := smtCurrent(t, s); got != second {
		t.Errorf("%s is the only one left", got)
	}
	// Among the rejected the order is the same.
	smtMeta(t, s, second, map[string]string{dicomMetaReviewStatus: dicomReviewRejected})
	if got := smtCurrent(t, s); got != own {
		t.Errorf("%s", got)
	}
}

// An outline made before the series changed counts for nothing while there is
// another one, whoever chose it.
func TestCurrentOutlineIsNotOutOfDate(t *testing.T) {
	s, m := smtPhantom(t)
	smtMeta(t, s, serKey, map[string]string{metaParent: smtStudy})
	addTestDoc(t, s, "docs", smtStudy, dicomDocumentLang, "A study.", dicomMeta{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {"2025-01-10"}})
	own := smtOrgans(t, s, m, serKey, locate.Liver)[locate.Liver]
	model := smtModelMask(t, s, serKey)
	smtChoose(t, s, own)
	old := map[string]string{dicomMetaSeriesDigest: "before"}
	smtMeta(t, s, own, old)
	if got := smtCurrent(t, s); got != model {
		t.Errorf("%s is out of date", got)
	}
	timeline, err := s.dicomTimeline(t.Context(), &dicomTimelineRequest{Collection: "docs", SubjectID: "S1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, mask := range timeline.Studies[0].Series[0].Masks {
		if mask.Current != (mask.Key == model) || mask.Stale != (mask.Key == own) {
			t.Errorf("%+v", mask)
		}
	}
	report := mskDecode[dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study="+timeline.Studies[0].Key, nil, nil), http.StatusOK)
	if len(report.Organs) != 1 || report.Organs[0].MaskKey != model || len(report.NotReviewed) != 0 {
		t.Errorf("%+v %+v", report.Organs, report.NotReviewed)
	}
	// Not even when it is the only one that nobody rejected: it cannot be used.
	smtMeta(t, s, model, map[string]string{dicomMetaReviewStatus: dicomReviewRejected})
	if got := smtCurrent(t, s); got != model {
		t.Errorf("%s is out of date", got)
	}
	smtRefused(t, s, "/v1/dicom/mask/current", `{"collection":"docs","mask":"`+own+`"}`, http.StatusConflict)
	// With all of them out of date the other rules decide.
	smtMeta(t, s, model, old)
	if got := smtCurrent(t, s); got != own {
		t.Errorf("%s", got)
	}
}

func TestCompareOutlines(t *testing.T) {
	made := func(at string) *dicomMadeByModel { return &dicomMadeByModel{At: at} }
	order := []*dicomMaskInfo{
		{Key: "confirmed", ReviewStatus: dicomReviewConfirmed, Made: made("1")},
		{Key: "own", ReviewStatus: dicomReviewCandidate},
		{Key: "new", Made: made("2")},
		{Key: "a", Made: made("1")},
		{Key: "b", Made: made("1")},
	}
	if !slices.IsSortedFunc(order, compareOutlines) {
		t.Error("the order is another one")
	}
	// Without a mask of a model nothing changes: both stay.
	two := []dicomMaskInfo{{Key: "x", SeriesKey: "s", Organ: "liver"}, {Key: "y", SeriesKey: "s", Organ: "liver"}}
	if got := currentOutlines(two); len(got) != 2 || otherOutlines(&two[0], two[:1]) != nil {
		t.Errorf("%+v", got)
	}
}

func TestChoosingAnOutlineIsRefused(t *testing.T) {
	s, m := smtServer(t)
	m.Table[0].Name = "bone"
	key := smtRun(t, s, smtSeries).Series[0].Masks[0].Key
	ask := func(status int, reason, mask string) {
		t.Helper()
		if got := smtRefused(t, s, "/v1/dicom/mask/current", `{"collection":"docs","mask":"`+mask+`"}`, status); reason != "" && got["reason"] != reason {
			t.Errorf("%v, want %s", got, reason)
		}
	}
	ask(http.StatusConflict, "noOrgan", key)
	ask(http.StatusNotFound, "", serKey+"/masks/none")
	ask(http.StatusBadRequest, "", "")
	if (&dicomMaskCurrentRequest{Mask: "x"}).validate() == nil {
		t.Error("no collection")
	}
	smtMeta(t, s, key, map[string]string{dicomMetaOrgan: "liver", dicomMetaReviewStatus: dicomReviewRejected})
	ask(http.StatusConflict, "rejected", key)
	smtMeta(t, s, key, map[string]string{dicomMetaReviewStatus: dicomReviewCandidate, dicomMetaImportState: dicomImportPartial})
	ask(http.StatusConflict, "", key)
	// Somebody changed the mask between reading and writing.
	doc, err := s.loadDocByRef("docs", key, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	mask := newDicomMaskInfo(doc)
	smtMeta(t, s, key, map[string]string{dicomMetaImportState: dicomImportComplete})
	if err := s.markCurrent(smtAlice(t), "docs", &mask, doc); err == nil {
		t.Error("a change was overwritten")
	}
	if err := s.markCurrent(smtAlice(t), "docs", &dicomMaskInfo{Key: key, SeriesKey: "dicom/none"}, doc); !errors.Is(err, errDicomNoSeries) {
		t.Error(err)
	}
	// Its series is gone.
	smtMeta(t, s, key, map[string]string{metaParent: "dicom/none"})
	ask(http.StatusNotFound, "", key)
}

// An organ is asked for by name, and the outline of the model is preferred.
func TestSegmentPrefersTheModel(t *testing.T) {
	s, m := smtPhantom(t)
	ask := func(organ string, status int) map[string]any {
		t.Helper()
		return smtRefused(t, s, "/v1/dicom/segment", `{"collection":"docs","key":"`+serKey+`","organ":"`+organ+`","prefer":"segmenter"}`, status)
	}
	why := func(answer map[string]any) string {
		f, _ := answer["fallback"].(map[string]any)
		reason, _ := f["reason"].(string)
		if message, _ := f["message"].(string); f != nil && message == "" {
			t.Errorf("%v", f)
		}
		return reason
	}
	url := s.Dicom.Segmenter.URL
	s.Dicom.Segmenter.URL = ""
	if got := ask("liver", http.StatusCreated); why(got) != dicomFallbackNotConfigured || got["source"] != dicomSourceBuiltin {
		t.Errorf("%v", got)
	}
	s.Dicom.Segmenter.URL = url
	if got := ask("liver", http.StatusCreated); why(got) != dicomFallbackNotRun {
		t.Errorf("%v", got)
	}
	smtOrgans(t, s, m, serKey, locate.Liver)
	key := smtModelMask(t, s, serKey)
	if got := ask("spleen", http.StatusCreated); why(got) != dicomFallbackNotInResult {
		t.Errorf("%v", got)
	}
	got := ask("liver", http.StatusCreated)
	model, _ := got["model"].(map[string]any)
	if got["key"] != key || got["source"] != dicomSourceSegmenter || got["fallback"] != nil || model["id"] != "test model" || got["organ"] != "liver" || got["reviewStatus"] != dicomReviewCandidate {
		t.Errorf("%v", got)
	}
	want := phantom.Organs["liver"].VolumeMl() * 1000
	if mm3, _ := got["volumeMm3"].(float64); math.Abs(mm3/want-1) > 0.2 {
		t.Errorf("%v mm³, drawn %.0f", got["volumeMm3"], want)
	}
	smtMeta(t, s, key, map[string]string{dicomMetaReviewStatus: dicomReviewRejected})
	if got := ask("liver", http.StatusCreated); why(got) != dicomFallbackUnusable {
		t.Errorf("%v", got)
	}
	// The mask fits an earlier state of the series.
	smtMeta(t, s, key, map[string]string{dicomMetaReviewStatus: dicomReviewCandidate, "seriesDigest": "0"})
	if got := ask("liver", http.StatusCreated); why(got) != dicomFallbackUnusable {
		t.Errorf("%v", got)
	}
	for body, want := range map[string]string{
		`"organ":"liver","prefer":"x"`:                                  "prefer must be",
		`"seeds":[{"slice":1,"row":1,"column":1}],"prefer":"segmenter"`: "prefer goes with organ",
	} {
		rec := mskCall(t, s, "/v1/dicom/segment", "application/json", `{"collection":"docs","key":"`+serKey+`",`+body+`}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
}

// When neither has the organ, the refusal says so of both.
func TestSegmentPrefersTheModelInVain(t *testing.T) {
	s, _ := smtServer(t)
	got := smtRefused(t, s, "/v1/dicom/segment", `{"collection":"docs",`+smtSeries+`,"organ":"liver","prefer":"segmenter"}`, http.StatusConflict)
	if f, _ := got["fallback"].(map[string]any); f["reason"] != dicomFallbackNotRun {
		t.Errorf("%v", got)
	}
	closeStorage(t, s, "docs")
	if _, _, err := s.storedModelOrgan(t.Context(), &dicomSegmentRequest{Collection: "docs", Key: serKey, Organ: "liver"}, revMemory(t)); err == nil {
		t.Error("the masks cannot be read")
	}
	if _, err := s.describeStoredMask(t.Context(), "docs", serKey+"/masks/x", revMemory(t)); err == nil {
		t.Error("there is no such mask")
	}
}

// Reports use the current outline and name the others.
func TestReportNamesTheSource(t *testing.T) {
	s, m := smtPhantom(t)
	const study = "dicom/2025-01-10"
	addTestDoc(t, s, "docs", study, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {"2025-01-10"}})
	own := smtOrgans(t, s, m, serKey, locate.Liver)[locate.Liver]
	theirs := smtModelMask(t, s, serKey)
	liver := func() *dicomReportOrgan {
		t.Helper()
		rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study="+study, nil, nil)
		r := mskDecode[*dicomReport](t, rec, http.StatusOK)
		if len(r.Organs) != 1 {
			t.Fatalf("%+v", r.Organs)
		}
		return &r.Organs[0]
	}
	if got := liver(); got.Source != dicomSourceBuiltin || got.Model != nil || got.MaskKey != own || len(got.OtherOutlines) != 1 || got.OtherOutlines[0].MaskKey != theirs {
		t.Errorf("%+v", got)
	}
	smtChoose(t, s, theirs)
	got := liver()
	if got.Source != dicomSourceSegmenter || got.Model == nil || got.Located || got.MaskKey != theirs || got.OtherOutlines[0].MaskKey != own || !slices.Contains(got.Notes, dicomCaveatSegmenter) {
		t.Errorf("%+v", got)
	}
	for _, line := range timRead(t, s) {
		if line.Current != (line.Key == theirs) {
			t.Errorf("%+v", line)
		}
	}
	// The outline that was chosen can be reviewed.
	if a := revAsk(t, s, serKey, theirs, ""); a.Mask.Key != theirs {
		t.Errorf("%+v", a.Mask)
	}
}

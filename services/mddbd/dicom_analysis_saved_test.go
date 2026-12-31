package main

import (
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bodycomp"
	"mddb/internal/storage"
)

// restarted leaves only what is stored, as after a restart of the server.
func restarted() { dicomAnalyses.forget("") }

func savedDoc(t *testing.T, s *Server, series, slot string) *storage.Doc {
	t.Helper()
	doc, err := s.loadDocByRef("docs", series+dicomAnalysesPart+slot, dicomDocumentLang)
	if err != nil && !errors.Is(err, errDocNotFound) {
		t.Fatal(err)
	}
	return doc
}

// onlyStored lets no analysis run, so that an answer has to come from the store.
func onlyStored(t *testing.T, ask func()) {
	t.Helper()
	free := segFill(t, dicomSegmentPlaces, dicomMaxSegments)
	defer free()
	restarted()
	ask()
}

func TestDicomAnalysisOutlastsTheServer(t *testing.T) {
	s := trunkServer(t)
	keys := []string{`"key":"` + trunkBefore + `"`, `"key":"` + trunkAfter + `"`}
	ask := func() []any {
		var out []any
		for _, key := range keys {
			out = append(out, anaAsk[dicomSpineAnswer](t, s, "spine", key).Spine, anaAsk[dicomAortaAnswer](t, s, "aorta", key).Aorta, anaAsk[dicomBodyAnswer](t, s, "body", key).Body)
		}
		return append(out, anaAsk[dicomSpineComparison](t, s, "spine/compare", trunkPair).Comparison,
			anaAsk[dicomAortaComparison](t, s, "aorta/compare", trunkPair).Comparison, anaAsk[dicomBodyComparison](t, s, "body/compare", trunkPair).Comparison)
	}
	first := ask()
	onlyStored(t, func() {
		if again := ask(); !reflect.DeepEqual(again, first) {
			t.Error("a stored result differs from the measured one")
		}
	})
	m := dicomMeta(savedDoc(t, s, trunkBefore, dicomAnalysisSpine).Meta)
	for name, want := range map[string]string{metaKind: dicomKindAnalysis, metaParent: trunkBefore, dicomMetaSubjectID: "S7", dicomMetaStudyDate: "2024-01-10",
		dicomMetaAnalysis: dicomAnalysisSpine, dicomMetaAnalysisVersion: "1", dicomMetaAnalysisSoftware: "mddbd " + VERSION} {
		if m.text(name) != want {
			t.Errorf("%s is %q, want %q", name, m.text(name), want)
		}
	}
	if m.text(dicomMetaAnalysisOptions) == "" {
		t.Error("the options are not named")
	}
}

// The last result with other options has a place of its own, and the one with the
// default options comes first where any will do.
func TestDicomAnalysisWithOtherOptions(t *testing.T) {
	s := trunkServer(t)
	ask := func(offset string) *dicomSpineAnswer {
		return anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`","options":{"maxOffsetMm":`+offset+`}`)
	}
	latest := func() any {
		d, err := s.openDicomSeries(t.Context(), "docs", trunkBefore)
		if err != nil {
			t.Fatal(err)
		}
		restarted()
		result, _ := s.latestAnalysis("docs", d, dicomAnalysisSpine)
		return result
	}
	ask("9")
	other := ask("8").Spine
	if got := latest(); !reflect.DeepEqual(got, other) {
		t.Errorf("not the last one: %+v", got)
	}
	onlyStored(t, func() {
		ask("8")
		if rec := anaCall(t, s, "spine", `"key":"`+trunkBefore+`","options":{"maxOffsetMm":9}`); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("a result that was replaced: %d", rec.Code)
		}
	})
	plain := anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`).Spine
	if got := latest(); !reflect.DeepEqual(got, plain) {
		t.Errorf("not the one with the default options: %+v", got)
	}
}

// A result of another version or of other slices, and one that is damaged, is made
// again.
func TestDicomAnalysisIsMadeAgain(t *testing.T) {
	s := trunkServer(t)
	ask := func() int { return anaCall(t, s, "spine", `"key":"`+trunkBefore+`"`).Code }
	for name, damage := range map[string]func(*storage.Doc){
		"another version": func(d *storage.Doc) { d.Meta[dicomMetaAnalysisVersion] = []string{"0"} },
		"other slices":    func(d *storage.Doc) { d.Meta[dicomMetaSeriesDigest] = []string{"old"} },
		"no numbers":      func(d *storage.Doc) { d.Meta[dicomMetaMaskBits] = []string{newMaskBits()} },
		"no result": func(d *storage.Doc) {
			ref := maskRef{"docs", d.ID, first(d.Meta[dicomMetaMaskBits])}
			if err := s.writeAnalysis(ref, []byte(`{"options":"x","result":7}`)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		if got := ask(); got != http.StatusOK {
			t.Fatalf("%s: %d", name, got)
		}
		doc := savedDoc(t, s, trunkBefore, dicomAnalysisSpine)
		doc.Meta = maps.Clone(doc.Meta)
		damage(doc)
		addTestDoc(t, s, "docs", doc.Key, doc.Lang, string(doc.ContentMD), doc.Meta)
		onlyStored(t, func() {
			if got := ask(); got != http.StatusServiceUnavailable {
				t.Errorf("%s: %d, want it to be measured again", name, got)
			}
		})
	}
}

func TestDicomAnalysisOfAReaderIsStored(t *testing.T) {
	s := trunkServer(t)
	if err := s.AuthManager.SetPermission(&Permission{Username: "nobby", Collection: "docs", Read: true}); err != nil {
		t.Fatal(err)
	}
	ask := func(key string) {
		t.Helper()
		rec := owuiCall(s, &JWTClaims{Username: "nobby"}, http.MethodPost, "/v1/dicom/spine", strings.NewReader(`{"collection":"docs","key":"`+key+`"}`),
			map[string]string{"Content-Type": "application/json"})
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	}
	if ask(trunkBefore); savedDoc(t, s, trunkBefore, dicomAnalysisSpine) == nil {
		t.Error("the measurement of a reader is not stored")
	}
	s.Mode = ModeRead
	if ask(trunkAfter); savedDoc(t, s, trunkAfter, dicomAnalysisSpine) != nil {
		t.Error("a read-only server wrote")
	}
}

// Stored results go with the series, and nobody writes one by hand.
func TestDicomAnalysisGoesWithTheSeries(t *testing.T) {
	s := trunkServer(t)
	ask := `"key":"` + trunkBefore + `"`
	anaAsk[dicomSpineAnswer](t, s, "spine", ask)
	anaAsk[dicomSpineAnswer](t, s, "spine", ask+`,"options":{"maxOffsetMm":9}`)
	refs := []maskRef{}
	for _, slot := range dicomAnalysisSlots(dicomAnalysisSpine) {
		doc := savedDoc(t, s, trunkBefore, slot)
		refs = append(refs, maskRef{"docs", doc.ID, first(doc.Meta[dicomMetaMaskBits])})
	}
	rec := mskCall(t, s, "/v1/add", "application/json", `{"collection":"docs","key":"x","lang":"en","contentMd":"x","meta":{"kind":["dicomAnalysis"]}}`)
	if rec.Code < http.StatusBadRequest {
		t.Errorf("a client wrote an analysis: %d", rec.Code)
	}
	if err := s.deleteDocumentInternal("docs", trunkBefore, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	for i, slot := range dicomAnalysisSlots(dicomAnalysisSpine) {
		if savedDoc(t, s, trunkBefore, slot) != nil {
			t.Errorf("%s is left", slot)
		}
		if data, err := s.readAnalysis(refs[i]); err == nil {
			t.Errorf("%d bytes of %s are left", len(data), slot)
		}
	}
	if !slices.Contains(dicomModuleKinds, dicomKindAnalysis) {
		t.Error("the kind is not one of the module")
	}
}

// An unreadable result does not keep the series from being deleted.
func TestDicomAnalysisUnreadableAtDeletion(t *testing.T) {
	s := trunkServer(t)
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`)
	cmpBreakDoc(t, s, trunkBefore+dicomAnalysesPart+dicomAnalysisSpine, dicomDocumentLang)
	if err := s.deleteDocumentInternal("docs", trunkBefore, dicomDocumentLang); err != nil {
		t.Error(err)
	}
}

// A failure to store does not take the result from the caller.
func TestDicomAnalysisThatCannotBeStored(t *testing.T) {
	s := trunkServer(t)
	name := dicomAnalysisName{kind: dicomAnalysisBody}
	if err := s.putAnalysis(t.Context(), "docs", "dicom/none", name, bodycomp.Options{}, nil); err == nil {
		t.Error("stored without a series")
	}
	s.saveAnalysis(t.Context(), "docs", "dicom/none", name, bodycomp.Options{}, &bodycomp.Body{})
	closeStorage(t, s, "docs")
	if err := s.writeAnalysis(maskRef{"docs", "x", newMaskBits()}, nil); err == nil {
		t.Error("written to a closed database")
	}
	if _, err := s.readAnalysis(maskRef{"docs", "x", "y"}); err == nil {
		t.Error("read from a closed database")
	}
}

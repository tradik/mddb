package main

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

// What cannot be read or written is an error, and no answer with a part missing.

func TestDicomFollowedFociOfAFailedReview(t *testing.T) {
	s, a := hisServer(t)
	dicomAnalyses.forget("")
	q := usualReview("docs", regLater, a.Mask.Key)
	q.Reference = "dicom/none"
	if _, err := s.followedFoci(t.Context(), q); err == nil {
		t.Error("foci in the axes of a mask that is not there")
	}
	// The mask of another date cannot be read.
	q.Reference = ""
	for _, date := range a.FocusHistory[0].Dates {
		if date.MaskKey != a.Mask.Key {
			cmpBreakDoc(t, s, date.MaskKey, dicomDocumentLang)
		}
	}
	if _, err := s.reviewDicomMask(t.Context(), q); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
}

func TestDicomReportOfAnUnreadableFact(t *testing.T) {
	s := facServer(t)
	addAll := facSet(t, s, `{"fact":"diabetes","answer":"no"}`, http.StatusOK)
	study, err := s.loadDocByRef("docs", "dicom/"+revFirst, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	key := facOne(t, addAll.Facts, "diabetes", dicomSourceClinician).Key
	evtBreak(t, s, key)
	if err := s.setFact(t.Context(), "docs", nil, key, dicomFactValue{Fact: "diabetes", Answer: "yes"}); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
	closeStorage(t, s, "docs")
	if _, err := s.factsOf("docs", "S1", nil); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
	if err := s.addPatient("docs", newDicomReport(study), study); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
}

func TestDicomEntryThatCannotBeDeleted(t *testing.T) {
	s := evtServer(t)
	key := hisEvent(t, s, `"date":"2023-04-12","kind":"other"`).Key
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error {
		// A bucket cannot be deleted like a value.
		_, err := tx.Bucket([]byte("rev")).CreateBucket(append(storage.RevPrefix("docs", genID("docs", key, dicomDocumentLang)), 'x'))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.deleteClinicalRecord(t.Context(), "docs", key, dicomKindEvent, errDicomNoEvent); err == nil {
		t.Error("deleted without its versions")
	}
}

// A report or a history lacks no part without saying so.
func TestDicomAnswersWithAnUnreadablePart(t *testing.T) {
	report := func(t *testing.T, s *Server) {
		t.Helper()
		hisGet[map[string]any](t, s, "report", "study="+expStudy, http.StatusInternalServerError)
	}
	t.Run("fact", func(t *testing.T) {
		s, _ := hisServer(t)
		set := facSet(t, s, `{"fact":"diabetes","answer":"no"}`, http.StatusOK)
		evtBreak(t, s, facOne(t, set.Facts, "diabetes", dicomSourceClinician).Key)
		report(t, s)
	})
	t.Run("calculation", func(t *testing.T) {
		s, a := hisServer(t)
		made := hisPost[*dicomHypothesesResponse](t, s, "hypotheses", hisFocus(t, a)+`,"store":true,"settings":{"factors":{`+hisFactors+`,"fragmentRemains":{"value":0.7}}}`, http.StatusOK)
		evtBreak(t, s, made.Stored.Key)
		report(t, s)
	})
	t.Run("explanation", func(t *testing.T) {
		s, _ := hisServer(t)
		key := expStudy + "/explanations/broken"
		addTestDoc(t, s, "docs", key, dicomDocumentLang, "x", map[string][]string{metaKind: {dicomKindExplanation}, metaParent: {expStudy}, dicomMetaSubjectID: {"S1"}})
		cmpBreakDoc(t, s, key, dicomDocumentLang)
		hisGet[map[string]any](t, s, "history", "subjectId=S1", http.StatusInternalServerError)
	})
	t.Run("decision", func(t *testing.T) {
		s, _ := hisServer(t)
		key := regLater + "/findings/broken"
		addTestDoc(t, s, "docs", key, dicomDocumentLang, "x", map[string][]string{metaKind: {dicomKindFinding}, metaParent: {regLater}, dicomMetaSubjectID: {"S1"}})
		cmpBreakDoc(t, s, key, dicomDocumentLang)
		hisGet[map[string]any](t, s, "history", "subjectId=S1", http.StatusInternalServerError)
	})
}

// leftInContext is that of a caller who leaves while a function runs.
type leftInContext struct {
	context.Context
	function string
}

func (c leftInContext) Err() error {
	callers := make([]uintptr, 64)
	frames := runtime.CallersFrames(callers[:runtime.Callers(2, callers)])
	for {
		frame, more := frames.Next()
		if strings.HasSuffix(frame.Function, "."+c.function) {
			return context.Canceled
		}
		if !more {
			return nil
		}
	}
}

func TestDicomReviewWithAnUnreadablePart(t *testing.T) {
	s, a := hisServer(t)
	set := facSet(t, s, `{"fact":"diabetes","answer":"no"}`, http.StatusOK)
	q := usualReview("docs", regLater, a.Mask.Key)
	for _, function := range []string{"DenseFoci", "focusHistories"} {
		if _, err := s.reviewDicomMask(leftInContext{t.Context(), function}, q); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", function, err)
		}
	}
	liver := dicomTestServer(t)
	key := livStore(t, liver, serKey, "2025-01-10", livBody(58), nil)
	if _, err := liver.reviewDicomMask(leftInContext{t.Context(), "liverReview"}, usualReview("docs", serKey, key)); !errors.Is(err, context.Canceled) {
		t.Errorf("a liver: %v", err)
	}
	evtBreak(t, s, facOne(t, set.Facts, "diabetes", dicomSourceClinician).Key)
	if _, err := s.reviewDicomMask(t.Context(), q); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
}

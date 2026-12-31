package main

import (
	"errors"
	"net/http"
	"testing"
)

var (
	impOtherPatient = dicomElement{0x0010, 0x0020, "LO", "SECRET-2"}
	impOtherSeries  = dicomElement{0x0020, 0x000E, "UI", "2.25.6"}
)

// A stored study belongs to one subject, be it a pseudonym or a given ID: an
// upload for another writes nothing of it, and says so without a name.
func TestDicomImportStudyHasOneSubject(t *testing.T) {
	s := impServer(t)
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	study, series := impDoc(t, s, impStudyKey), impDoc(t, s, impSeriesKey)
	refused := func(what string, fields map[string]string, files ...[]byte) {
		t.Helper()
		rec := impUpload(t, s, fields, files...)
		allOf(t, what, impWant(t, rec, http.StatusConflict).Error, "another subject", "delete it")
		noneOf(t, what, rec.Body.String(), "SECRET", first(study.Meta["subjectId"]))
		if a, b := impDoc(t, s, impStudyKey), impDoc(t, s, impSeriesKey); a.UpdatedAt != study.UpdatedAt || b.UpdatedAt != series.UpdatedAt {
			t.Errorf("%s: a document was written", what)
		}
		if n := len(impStored(t, s, impSeriesKey)); n != 1 {
			t.Errorf("%s: %d slices", what, n)
		}
		if _, err := s.loadDocByRef("docs", impStudyKey+"/2.25.6", "en_US"); !errors.Is(err, errDocNotFound) {
			t.Errorf("%s: a new series: %v", what, err)
		}
	}
	refused("another patient", nil, impFile(2, impOtherPatient))
	refused("a new series", nil, impFile(2, impOtherPatient, impOtherSeries), impFile(3, impOtherPatient, impOtherSeries))
	refused("a given subject", map[string]string{"subjectId": "case-17"}, impFile(1), impFile(1, impOtherSeries))

	// Next to a study that can be stored, the refusal is part of the answer.
	a := impWant(t, impUpload(t, s, map[string]string{"subjectId": "case-17"}, impFile(1), impFile(1, dicomElement{0x0020, 0x000D, "UI", "2.25.99"})), 200)
	if a.Added != 1 || a.Failed != 1 || a.Studies[0].Series[0].Error == "" || a.Studies[1].Series[0].Error != "" {
		t.Errorf("%+v", a)
	}

	// Series that lost their study document still belong to somebody.
	if err := s.deleteDocumentInternal("docs", impStudyKey, "en_US"); err != nil {
		t.Fatal(err)
	}
	a = impWant(t, impUpload(t, s, nil, impFile(2, impOtherPatient, impOtherSeries)), http.StatusConflict)
	allOf(t, "without a study document", a.Error, "another subject")
	// To move a study, delete it and import it again.
	if err := s.deleteDocumentInternal("docs", impSeriesKey, "en_US"); err != nil {
		t.Fatal(err)
	}
	impWant(t, impUpload(t, s, map[string]string{"subjectId": "case-17"}, impFile(1)), 200)
	impMeta(t, impDoc(t, s, impSeriesKey), "subjectId", "case-17")
}

// Another import may take the study over between two series of this one.
func TestDicomImportStudyTakenOver(t *testing.T) {
	s := impServer(t)
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs", subjectID: "S"}, result: &dicomImportResult{}}
	inv, err := im.readDicomHeaders(t.Context(), []dicomFile{impSource(1, impFile(1), func() {
		for _, key := range []string{impStudyKey, impSeriesKey} {
			if err := s.deleteDocumentInternal("docs", key, "en_US"); err != nil {
				t.Error(err)
			}
		}
		impWant(t, impUpload(t, s, nil, impFile(4)), 200)
	}), impSource(2, impFile(2, impOtherSeries), nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := im.importStudy(t.Context(), inv.studies[0]); err != nil {
		t.Fatal(err)
	}
	for _, r := range im.result.Studies[0].Series {
		allOf(t, "the series", r.Error, "another subject")
	}
	if _, err := s.loadDocByRef("docs", impStudyKey+"/2.25.6", "en_US"); !errors.Is(err, errDocNotFound) {
		t.Errorf("the second series: %v", err)
	}
}

// Documents that cannot be read say nothing about their subject: no import.
func TestDicomImportUnreadableOwner(t *testing.T) {
	s := impServer(t)
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	cmpBreakDoc(t, s, impStudyKey, dicomDocumentLang)
	impWant(t, impUpload(t, s, nil, impFile(2)), 500)
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs"}}
	closeStorage(t, s, "docs")
	if err := im.checkSeriesSubjects(&dicomImportStudy{uid: "2.25.31338"}); !errors.Is(err, errDicomDocumentRead) {
		t.Errorf("%v", err)
	}
}

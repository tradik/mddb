package main

import (
	"context"
	"errors"
	"slices"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/reference"
	"mddb/internal/segment"
	"mddb/internal/stats"
	"mddb/internal/stonefacts"
)

// Where the comparison with published values and the measurements of a stone end
// early, and what they say then.

// Two kidneys wait for the same facts, which are named once.
func TestDicomReferencesWaitForTheScan(t *testing.T) {
	s, _ := dscServer(t)
	revStore(t, s, regLater, revSecond, phantom.Plain(), -90, [3]float64{})
	phaOrgan(t, s, regLater, phantom.LeftKidney)
	phaOrgan(t, s, regLater, phantom.RightKidney)
	series, err := s.loadDocByRef("docs", regLater, dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	delete(series.Meta, dicomMetaContrast)
	addTestDoc(t, s, "docs", regLater, dicomDocumentLang, series.ContentMD, series.Meta)
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {revSecond}})
	study, err := s.loadDicomStudyDoc(t.Context(), "docs", expStudy)
	if err != nil {
		t.Fatal(err)
	}
	var ofPatient map[string][]string
	var ofScan []reference.Need
	revSweep(t, 1, func(ctx context.Context) error {
		ofPatient, ofScan, err = s.referencesWaiting(ctx, "docs", study, personAt(nil, "", ""))
		return err
	})
	if len(ofPatient[dicomFactBirthYear]) == 0 || len(ofScan) != 1 || ofScan[0].Fact != reference.FactContrast || !slices.Equal(ofScan[0].Entries, []string{"gao2011KidneyVolume"}) {
		t.Errorf("%v, %+v", ofPatient, ofScan)
	}
	// An entry of a table that names no fact of the patient, or no table at all.
	s.Dicom.ReferenceEntries = []reference.Entry{}
	if ofPatient, ofScan, err = s.referencesWaiting(t.Context(), "docs", study, personAt(nil, "", "")); err != nil || len(ofPatient)+len(ofScan) != 0 {
		t.Errorf("%v %v %v", ofPatient, ofScan, err)
	}
}

// Every way out of the measurement of a stone.
func TestDicomStoneThatCannotBeMeasured(t *testing.T) {
	s, _, a := expServer(t)
	mask, err := s.loadDicomMask(t.Context(), "docs", stnMask)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.DenseFoci) == 0 {
		t.Fatal("no focus")
	}
	options := s.stoneOptions(nil)
	q := &dicomReviewRequest{Collection: "docs", Key: regLater, Mask: stnMask, Organ: "leftKidney"}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	err = s.readDicomSeries(t.Context(), "docs", regLater, func(d *dicomSeries) error {
		in, _, err := s.stoneInput(t.Context(), d, q, mask, 1, true)
		if err != nil {
			return err
		}
		empty, err := segment.NewMask(mask.Mask.Dims())
		if err != nil {
			return err
		}
		in.Focus = empty
		if facts, err := stonefacts.Analyse(t.Context(), in, options); facts != nil || err == nil {
			t.Errorf("%+v %v", facts, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := (&dicomMemory{}).reserve(t.Context(), dicomMaskMemoryMost+1, errDicomReviewTooLarge); !errors.Is(err, errDicomReviewTooLarge) {
		t.Errorf("%v", err)
	}
	var none *dicomStoneHistory
	none.deidentify()
	w := &reportText{}
	if w.stoneHistory(&stonefacts.History{}); w.String() != "" {
		t.Errorf("%q", w.String())
	}
	(*dicomReportPatient)(nil).deidentify()
	r := &dicomReport{Limits: []string{"a"}}
	if r.withoutPatient(); r.Glossary != nil || len(r.Limits) != 1 {
		t.Errorf("%+v", r)
	}
	if (*dicomReferences)(nil).of(dicomScanFacts{}, nil) != nil {
		t.Error("values nobody asked for")
	}
	if u := (*stats.Uncertainty)(nil); withoutBasis(u) != nil {
		t.Error("an error out of nothing")
	}
}

// The store fails after the organs were measured.
func TestDicomReportWhenARecordCannotBeRead(t *testing.T) {
	s, _, _ := expServer(t)
	fact := facOne(t, facSet(t, s, `{"fact":"diabetes","answer":"no"}`, 200).Facts, "diabetes", dicomSourceClinician).Key
	study, err := s.loadDicomStudyDoc(t.Context(), "docs", expStudy)
	if err != nil {
		t.Fatal(err)
	}
	cmpBreakDoc(t, s, fact, dicomDocumentLang)
	if _, err := s.measureStudy(asContext(&JWTClaims{Username: "alice"}), "docs", study, "", nil, dicomReferenceChoice{}); err == nil {
		t.Error("a report without the facts")
	}
	ctx, cancel := context.WithCancel(asContext(&JWTClaims{Username: "alice"}))
	cancel()
	if _, err := s.dicomReport(ctx, &dicomReportRequest{Collection: "docs", Study: expStudy, MeasureMissing: true}); err == nil {
		t.Error("a report for nobody")
	}
}

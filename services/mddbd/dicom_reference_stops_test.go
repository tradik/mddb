package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/locate"
	"mddb/internal/phantom"
	"mddb/internal/reference"
	"mddb/internal/review"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/stats"
	"mddb/internal/stonefacts"
	"mddb/internal/storage"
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

// What was measured is read again for the facts it waits for, and a request that ends
// meanwhile gets no half of the list.
func TestDicomReferencesOfAnalysesStop(t *testing.T) {
	s := trunkServer(t)
	doc, err := s.loadDicomSeriesDoc(t.Context(), "docs", trunkBefore)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := s.openDicomSeries(t.Context(), "docs", trunkBefore)
	if err != nil {
		t.Fatal(err)
	}
	middle := spine.Place{Voxel: segment.Point{Slice: 20, Row: 60, Column: 60}}
	dicomAnalyses.keep(opened.analysisName(dicomAnalysisSpine), &spine.Spine{LabelsCertain: true,
		Vertebrae: []spine.Vertebra{{Label: "L1", Level: 1, Centre: middle, TrabecularHu: new(150.0)}}})
	dicomAnalyses.keep(opened.analysisName(dicomAnalysisAorta), &aorta.Aorta{Contrast: true})
	asked := 0
	ask := func(ctx context.Context) error {
		return s.askForAnalyses(ctx, "docs", "dicom/71", []storage.Doc{*doc}, func(_ dicomScanFacts, list []reference.Measurement) { asked += len(list) })
	}
	revSweep(t, 1, ask)
	if asked == 0 {
		t.Error("nothing was measured")
	}
	if list, contrast, err := s.analysisMeasurements(t.Context(), "docs", trunkBefore, nil); list != nil || contrast != nil || err != nil {
		t.Errorf("%v %v %v", list, contrast, err)
	}
	cmpBreakDoc(t, s, "dicom/71", dicomDocumentLang)
	if p, err := s.personOfSeries(t.Context(), "docs", trunkBefore); err == nil {
		t.Errorf("the patient of a study that cannot be read: %+v", p)
	}
	if list, err := s.analysisReferences(t.Context(), &dicomAnalysisTarget{Collection: "docs", Key: trunkBefore}, dicomReferenceChoice{}, nil, nil); list != nil || err == nil {
		t.Errorf("%v %v", list, err)
	}
	closeStorage(t, s, "docs")
	if err := ask(t.Context()); err == nil {
		t.Error("read from a closed database")
	}
}

func TestDicomStoneAtTheLimits(t *testing.T) {
	s, _, _ := expServer(t)
	mask, err := s.loadDicomMask(t.Context(), "docs", stnMask)
	if err != nil {
		t.Fatal(err)
	}
	q := &dicomReviewRequest{Collection: "docs", Key: regLater, Mask: stnMask, Organ: "leftKidney"}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	err = s.readDicomSeries(t.Context(), "docs", regLater, func(d *dicomSeries) error {
		frame, err := d.dicomFrame()
		if err != nil {
			return err
		}
		structure, err := d.reviewStructure(t.Context(), review.Kidney, &dicomAlignment{own: frame}, mask, revMemory(t))
		if err != nil {
			return err
		}
		foci, err := structure.DenseFoci(t.Context(), 130, 2)
		if err != nil || len(foci.List) == 0 {
			t.Fatal(foci, err)
		}
		in, _, err := s.stoneInput(t.Context(), d, q, mask, 1, true)
		if err != nil {
			return err
		}
		options := s.stoneOptions(nil)
		if _, err := measureStone(t.Context(), in, structure, &foci.List[0], options, revMemory(t), dicomMaskMemoryMost); !errors.Is(err, errDicomReviewTooLarge) {
			t.Errorf("a stone without memory: %v", err)
		}
		options.MaxBytes = 1
		if stone, err := measureStone(t.Context(), in, structure, &foci.List[0], options, revMemory(t), 0); err != nil || stone.facts != nil || stone.reason == "" {
			t.Errorf("%+v %v", stone, err)
		}
		// The series is changed by somebody while it is reviewed.
		cmpBreakDoc(t, s, regLater, dicomDocumentLang)
		q.References.personHidden = true
		if err := s.reviewReferences(t.Context(), q, &dicomReviewed{mask: &mask.dicomMaskInfo}, &dicomReviewAnswer{}); err == nil {
			t.Error("values of a series that cannot be read were compared")
		}
		if _, _, err := s.stoneInput(t.Context(), d, q, mask, 1, true); err == nil {
			t.Error("a series that cannot be read was measured")
		}
		return nil
	})
	if err == nil {
		t.Error("the change of the series was not noticed")
	}
}

// A liver waits for what its density is held against, not only its volume.
func TestDicomLiverDensityWaitsForFacts(t *testing.T) {
	entries := func(names ...string) []string {
		s, _ := dscServer(t)
		c := phaCT(phantom.Plain(), phantom.Supine)
		c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID], c.meta[metaParent] = revSecond, "S1", expStudy
		delete(c.meta, dicomMetaContrast)
		c.store(t, s, "docs", regLater)
		for _, name := range names {
			phaOrgan(t, s, regLater, locate.Organ(name))
		}
		addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {revSecond}})
		study, err := s.loadDicomStudyDoc(t.Context(), "docs", expStudy)
		if err != nil {
			t.Fatal(err)
		}
		ofPatient, ofScan, err := s.referencesWaiting(t.Context(), "docs", study, personAt(nil, "", ""))
		if err != nil || len(ofScan) == 0 {
			t.Fatal(ofScan, err)
		}
		return slices.Concat(ofPatient[dicomFactBirthYear], ofScan[0].Entries)
	}
	density, against := []string{}, []string{}
	for _, e := range reference.Entries() {
		switch {
		case e.Place == reference.Liver && e.Measurement == reference.MeanHu:
			density = append(density, e.ID)
		case e.Measurement == reference.LiverMinusSpleenHu:
			against = append(against, e.ID)
		}
	}
	has := func(list, wanted []string) bool {
		return slices.ContainsFunc(wanted, func(id string) bool { return slices.Contains(list, id) })
	}
	alone, both := entries("liver"), entries("liver", "spleen")
	if !has(alone, density) || has(alone, against) || !has(both, density) || !has(both, against) {
		t.Errorf("alone %v, with the spleen %v; the table has %v and %v", alone, both, density, against)
	}
}

func TestDicomReviewWithoutThePatient(t *testing.T) {
	s, _ := dscServer(t)
	c := phaCT(phantom.Plain(), phantom.Supine)
	c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID], c.meta[metaParent] = revSecond, "S1", expStudy
	c.store(t, s, "docs", regLater)
	phaOrgan(t, s, regLater, locate.Spleen)
	addTestDoc(t, s, "docs", expStudy, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}, dicomMetaStudyDate: {revSecond}})
	cmpBreakDoc(t, s, expStudy, dicomDocumentLang)
	rec := mskCall(t, s, "/v1/dicom/review", "application/json", `{"collection":"docs","key":"`+regLater+`","mask":"`+dicomMaskKey(regLater, "spleen")+`"}`)
	if rec.Code < http.StatusInternalServerError {
		t.Errorf("a review whose references cannot be worked out: %d %s", rec.Code, rec.Body)
	}
}

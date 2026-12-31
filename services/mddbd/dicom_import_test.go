package main

import (
	"slices"
	"strings"
	"testing"

	"mddb/internal/dicom"
)

// A ZIP of a CT series becomes one study and one series document with the
// pixels in order, and nothing that identifies the person.
func TestDicomImportZip(t *testing.T) {
	s := impServer(t)
	logs := captureLog(t)
	rec := impUpload(t, s, nil, impZip(t,
		impEntry{"viewer/", nil}, impEntry{"../../README.TXT", []byte("hello")},
		impEntry{"a", impFile(3)}, impEntry{"b", impFile(1)}, impEntry{"c", impFile(2)}, impEntry{"again", impFile(2)}))
	a := impWant(t, rec, 200)
	if a.Added != 1 || a.Failed != 0 || a.Skipped != 1 || len(a.Problems) != 0 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s", rec.Body)
	}
	subject := dicom.Pseudonym(s.Dicom.PseudonymKey, "\x00SECRET-4711")
	want := dicomSeriesResult{Key: impSeriesKey, SliceCount: 3, ImportState: "complete", HasPixels: true}
	if st := a.Studies[0]; st.Key != impStudyKey || st.SubjectID != subject || *st.Series[0] != want {
		t.Fatalf("%s", rec.Body)
	}
	if got := impStored(t, s, impSeriesKey); !slices.Equal(got, []int{10, 20, 30}) {
		t.Errorf("stored %v", got)
	}
	study, series := impDoc(t, s, impStudyKey), impDoc(t, s, impSeriesKey)
	for key, value := range map[string]string{
		"kind": "dicomStudy", "subjectId": subject, "studyInstanceUid": "2.25.31338",
		"studyDate": "2025-01-10", "modality": "CT", "bodyPart": "CHEST",
	} {
		impMeta(t, study, key, value)
	}
	if len(study.Meta) != 6 {
		t.Errorf("study metadata %v", study.Meta)
	}
	for key, value := range map[string]string{
		"kind": "dicomSeries", "parent": impStudyKey, "subjectId": subject, "studyInstanceUid": "2.25.31338",
		"studyDate": "2025-01-10", "modality": "CT", "bodyPart": "CHEST", "seriesInstanceUid": "2.25.40000",
		"frameOfReferenceUid": "2.25.31339", "sliceCount": "3", "sliceThickness": "1.25", "pixelSpacing": `0.7\0.8`,
		"kernel": "B30f", "kvp": "120", "contrast": "unknown", "orientation": `1\0\0\0\1\0`, "coverageMm": "3.750",
		"burnedIn": "no", "recognizable": "unknown", "hasPixels": "true", "calibrated": "true", "importState": "complete",
	} {
		impMeta(t, series, key, value)
	}
	if len(series.Meta) != 22 {
		t.Errorf("series metadata %v", series.Meta)
	}
	allOf(t, "the study", study.ContentMD, "# CT study of CHEST, 2025-01-10", "- **Modality:** CT")
	allOf(t, "the series", series.ContentMD, "# CT series of CHEST, 2025-01-10", "- **Slices:** 3\n", "Hounsfield units",
		"- **Pixel spacing (row, column):** 0.7, 0.8 mm", "- **Pixels:** stored")
	noneOf(t, "the documents and the log", study.ContentMD+series.ContentMD+logs.String(), dicomPrivate...)
}

// The manifest carries the padding value, the statistics leave it out, and
// the window is the file's or the usual one for CT.
func TestDicomImportPaddingAndStatistics(t *testing.T) {
	s := impServer(t)
	padding := dicomElement{0x0028, 0x0120, "US", uint16Value(20)}
	impWant(t, impUpload(t, s, nil, impFile(1), impFile(2, padding), impFile(3, padding)), 200)
	r, err := s.openVolume("docs", genID("docs", impSeriesKey, "en_US"))
	if err != nil {
		t.Fatal(err)
	}
	m := r.manifest
	if m.PaddingValue == nil || *m.PaddingValue != 20 {
		t.Fatalf("padding %v", m.PaddingValue)
	}
	st := m.Statistics
	var count int64
	for _, n := range st.Histogram.Counts {
		count += n
	}
	if st.Min != 10-1024 || st.Max != 35-1024 || count != 17 {
		t.Errorf("statistics %+v %+v", st, st.Histogram)
	}
	if m.Window == nil || m.Window.Center != 40 || m.Window.Width != 400 {
		t.Errorf("window %+v", m.Window)
	}
	impWant(t, impUpload(t, s, nil, impFile(1, dicomElement{0x0020, 0x000E, "UI", "2.25.6"})), 200)
	if r, _ = s.openVolume("docs", genID("docs", impStudyKey+"/2.25.6", "en_US")); r.manifest.PaddingValue != nil {
		t.Error("a padding value nobody gave")
	}
}

// The same files again change nothing; further slices join the series and
// close its gap; facts about slices that stay keep counting.
func TestDicomImportAgainAndMerge(t *testing.T) {
	s := impServer(t)
	impWant(t, impUpload(t, s, nil, impSeriesZip(t, 1, 2, 5)), 200)
	first := impDoc(t, s, impSeriesKey)
	impMeta(t, first, "geometryIssues", "sliceGap")
	a := impWant(t, impUpload(t, s, nil, impSeriesZip(t, 1, 2, 5)), 200)
	again := impDoc(t, s, impSeriesKey)
	if a.Updated != 1 || a.Added != 0 || again.ContentMD != first.ContentMD || len(again.Meta) != len(first.Meta) || again.AddedAt != first.AddedAt {
		t.Errorf("a repeated import changed the series: %v %v", first, again)
	}
	unmarked := dicomElement{0x0028, 0x0301, "CS", ""}
	a = impWant(t, impUpload(t, s, nil, impFile(3, unmarked), impFile(4, unmarked)), 200)
	if a.Studies[0].Series[0].SliceCount != 5 {
		t.Errorf("%+v", a.Studies[0].Series[0])
	}
	merged := impDoc(t, s, impSeriesKey)
	impMeta(t, merged, "geometryIssues")
	impMeta(t, merged, "sliceCount", "5")
	impMeta(t, merged, "burnedIn", "unknown")
	if got := impStored(t, s, impSeriesKey); !slices.Equal(got, []int{10, 20, 30, 40, 50}) {
		t.Errorf("stored %v", got)
	}
	// Slices of another size do not fit the stored ones.
	wide := []dicomElement{{0x0028, 0x0011, "US", uint16Value(1)}, {0x7FE0, 0x0010, "OW", "abcd"}}
	a = impWant(t, impUpload(t, s, nil, impFile(6, wide...)), 409)
	allOf(t, "the error", a.Error, "do not match those stored", "slice size")
	a = impWant(t, impUpload(t, s, nil, impJPEG(7)), 400)
	allOf(t, "the error", a.Error, "transfer syntax not supported", "unchanged")
	if doc := impDoc(t, s, impSeriesKey); doc.UpdatedAt != merged.UpdatedAt || !dicomMeta(doc.Meta).imported() {
		t.Error("a refused import changed the document")
	}
}

// The caller's subject and body part win, from the form and from the
// metadata; other metadata goes along; the keys of the import are its own.
func TestDicomImportCallerMetadata(t *testing.T) {
	s := impServer(t)
	s.Dicom.PseudonymKey = nil
	a := impWant(t, impUpload(t, s, nil, impFile(1)), 400)
	allOf(t, "the error", a.Error, "subject")

	a = impWant(t, impUpload(t, s, map[string]string{"subjectId": " case-17 ", "bodyPart": "THORAX",
		"meta": `{"project":["p1"],"subjectId":["other"]}`}, impFile(1)), 200)
	if a.Studies[0].SubjectID != "case-17" {
		t.Errorf("%+v", a.Studies[0])
	}
	for _, key := range []string{impStudyKey, impSeriesKey} {
		doc := impDoc(t, s, key)
		impMeta(t, doc, "subjectId", "case-17")
		impMeta(t, doc, "bodyPart", "THORAX")
		impMeta(t, doc, "project", "p1")
	}
	for name, meta := range map[string]string{
		"is set by the import": `{"burnedIn":["no"]}`, "one value": `{"subjectId":["a","b"]}`,
		"longer than 128": `{"subjectId":["` + strings.Repeat("x", 129) + `"]}`,
	} {
		a := impWant(t, impUpload(t, s, map[string]string{"meta": meta}, impFile(1)), 400)
		allOf(t, "the error", a.Error, name)
	}
	a = impWant(t, impUpload(t, s, map[string]string{"subjectId": "\xff"}, impFile(1)), 400)
	allOf(t, "the error", a.Error, "UTF-8")
}

// Names and descriptions are kept only when the operator says so.
func TestDicomImportKeepsWhatIsAllowed(t *testing.T) {
	s := impServer(t)
	s.Dicom.KeepDescriptions, s.Dicom.KeepIdentifiers = true, true
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	study := impDoc(t, s, impStudyKey)
	impMeta(t, study, "description", "WORDS-STUDY")
	impMeta(t, study, "patientName", "Dr TEST Q PHANTOM")
	impMeta(t, study, "patientId", "SECRET-4711")
	impMeta(t, study, "patientBirthDate", "1970-01-02")
	noneOf(t, "the text", study.ContentMD, "Dr TEST", "PHANTOM", "SECRET", "1970")
	series := impDoc(t, s, impSeriesKey)
	impMeta(t, series, "description", "WORDS-SERIES")
	impMeta(t, series, "patientName")
}

// A study in two uploads lists the modalities and body parts of both.
func TestDicomImportStudyOfTwoSeries(t *testing.T) {
	s := impServer(t)
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	xray := []dicomElement{
		{0x0008, 0x0060, "CS", "DX"}, {0x0020, 0x000E, "UI", "2.25.7"}, {0x0018, 0x0015, "CS", "HAND"}, {0x0028, 0x1054, "LO", "HU"},
		{0x0020, 0x0032, "DS", ""}, {0x0020, 0x0037, "DS", ""}, {0x0020, 0x0052, "UI", ""}, {0x0008, 0x0020, "DA", ""},
		{0x0018, 0x0050, "DS", ""}, {0x0028, 0x0004, "CS", ""}, {0x0028, 0x0030, "DS", ""}, {0x0018, 0x1164, "DS", `0.1\0.1`},
	}
	impWant(t, impUpload(t, s, nil, impFile(9, xray...)), 200)
	study, series := impDoc(t, s, impStudyKey), impDoc(t, s, impStudyKey+"/2.25.7")
	impMeta(t, study, "modality", "CT", "DX")
	impMeta(t, study, "bodyPart", "CHEST", "HAND")
	impMeta(t, series, "calibrated", "false") // never for a projection
	for _, key := range []string{"pixelSpacing", "orientation", "coverageMm", "sliceThickness", "studyDate", "geometryIssues"} {
		impMeta(t, series, key)
	}
	allOf(t, "the series", series.ContentMD, "# DX series of HAND\n", "not calibrated")
	r, err := s.openVolume("docs", genID("docs", series.Key, "en_US"))
	if err != nil {
		t.Fatal(err)
	}
	if m := r.manifest; m.Geometry != nil || m.PhotometricInterpretation != "MONOCHROME2" || m.PixelSpacing.Anatomical || m.Window == nil {
		t.Errorf("manifest %+v", m)
	}
}

// Frames of one file are slices without a place in space.
func TestDicomImportFrames(t *testing.T) {
	s := impServer(t)
	frames := []dicomElement{{0x0028, 0x0008, "IS", "3"}, {0x7FE0, 0x0010, "OW", impPixels(1) + impPixels(2) + impPixels(3)}}
	impWant(t, impUpload(t, s, nil, impFile(4, frames...), impFile(2, frames...)), 200)
	if got := impStored(t, s, impSeriesKey); !slices.Equal(got, []int{10, 20, 30, 10, 20, 30}) {
		t.Errorf("stored %v", got)
	}
}

// A localizer among the slices does not decide what the series is, also when
// it comes first; values without a rescale are stored as they are.
func TestDicomImportLocalizer(t *testing.T) {
	s := impServer(t)
	plain := []dicomElement{{0x0028, 0x1052, "DS", ""}, {0x0028, 0x1053, "DS", ""}}
	localizer := append([]dicomElement{{0x0028, 0x0011, "US", uint16Value(1)}, {0x7FE0, 0x0010, "OW", "abcd"}}, plain...)
	a := impWant(t, impUpload(t, s, nil, impFile(1, localizer...), impFile(2, plain...), impFile(3, plain...)), 200)
	if len(a.Problems) != 1 || a.Problems[0].Entry != 1 || a.Studies[0].Series[0].SliceCount != 2 {
		t.Errorf("%+v", a)
	}
	impMeta(t, impDoc(t, s, impSeriesKey), "calibrated", "false")
	if got := impStored(t, s, impSeriesKey); !slices.Equal(got, []int{20, 30}) {
		t.Errorf("stored %v", got)
	}
}

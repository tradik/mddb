package main

import (
	"path"
	"slices"
	"testing"

	"mddb/internal/dicom"
	"mddb/internal/locate"
	"mddb/internal/phantom"
)

func TestDicomAgeBand(t *testing.T) {
	for name, c := range map[string]struct {
		age, birth, want string
	}{
		"stated":              {"043Y", "", "40-44"},
		"stated wins":         {"045Y", "1990-01-01", "45-49"},
		"months":              {"030M", "", "0-4"},
		"weeks":               {"012W", "", "0-4"},
		"days":                {"003D", "", "0-4"},
		"oldest":              {"097Y", "", "90+"},
		"not a number":        {"0xxY", "1980-06-15", "45-49"},
		"day before birthday": {"", "1980-06-16", "40-44"},
		"month to come":       {"", "1980-07-01", "40-44"},
		"on the birthday":     {"", "1980-06-15", "45-49"},
		"born later":          {"", "2030-01-01", ""},
		"nothing":             {"", "", ""},
		"unknown unit":        {"043X", "", ""},
	} {
		if got := dicomAgeBand(&dicom.Identity{PatientAge: c.age, PatientBirthDate: c.birth}, "2025-06-15"); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestDicomDemographicsNear(t *testing.T) {
	own := dicomDemographics{"F", "85-89"}
	for other, want := range map[dicomDemographics]bool{
		{"F", "85-89"}: true, {"F", "80-84"}: true, {"F", "90+"}: true, {"F", "75-79"}: false, {"M", "85-89"}: false,
	} {
		if own.near(other) != want {
			t.Errorf("%v", other)
		}
	}
}

// The two facts are stored only when the operator says so, and an import with
// the setting off removes them, from the history as well.
func TestDicomImportKeepsDemographics(t *testing.T) {
	s := impServer(t)
	file := impFile(1, dicomElement{0x0010, 0x0040, "CS", "F"}, dicomElement{0x0010, 0x1010, "AS", "043Y"},
		dicomElement{0x0010, 0x1020, "DS", "1.684"}, dicomElement{0x0010, 0x1030, "DS", "71.25"})
	impWant(t, impUpload(t, s, nil, file), 200)
	impMeta(t, impDoc(t, s, impStudyKey), dicomMetaPatientSex)

	s.Dicom.KeepDemographics = true
	impWant(t, impUpload(t, s, nil, file), 200)
	study := impDoc(t, s, impStudyKey)
	impMeta(t, study, dicomMetaPatientSex, "F")
	impMeta(t, study, dicomMetaPatientAgeBand, "40-44")
	impMeta(t, study, dicomMetaPatientWeight, "71.3")
	impMeta(t, study, dicomMetaPatientHeight, "1.68")
	impMeta(t, study, dicomMetaPatientBirthDate)
	impMeta(t, impDoc(t, s, impSeriesKey), dicomMetaPatientSex)
	noneStored(t, s, "043Y", "1970-01-02")
	a, err := s.dicomTimeline(t.Context(), &dicomTimelineRequest{Collection: "docs", SubjectID: first(study.Meta[dicomMetaSubjectID])})
	if err != nil || a.Studies[0].PatientSex != "F" || a.Studies[0].PatientAgeBand != "40-44" || *a.Studies[0].PatientWeightKg != 71.3 || *a.Studies[0].PatientHeightM != 1.68 {
		t.Errorf("%+v %v", a, err)
	}

	s.Dicom.KeepDemographics = false
	impWant(t, impUpload(t, s, nil, file), 200)
	noneStored(t, s, "40-44", "71.3")

	// What is no sex DICOM defines is left out, and so is a height in cm and a
	// weight nobody entered.
	s.Dicom.KeepDemographics = true
	impWant(t, impUpload(t, s, nil, impFile(1, dicomElement{0x0010, 0x0040, "CS", "X"},
		dicomElement{0x0010, 0x1020, "DS", "168"}, dicomElement{0x0010, 0x1030, "DS", "0"})), 200)
	impMeta(t, impDoc(t, s, impStudyKey), dicomMetaPatientWeight)
	impMeta(t, impDoc(t, s, impStudyKey), dicomMetaPatientHeight)
	impMeta(t, impDoc(t, s, impStudyKey), dicomMetaPatientSex)
	impMeta(t, impDoc(t, s, impStudyKey), dicomMetaPatientAgeBand, "55-59")
}

// demStudy stores the study document of a series.
func demStudy(t *testing.T, s *Server, series, subject, sex, band string) {
	t.Helper()
	m := dicomMeta{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {subject}}
	m.set(dicomMetaPatientSex, sex)
	m.set(dicomMetaPatientAgeBand, band)
	addTestDoc(t, s, "docs", path.Dir(series), dicomDocumentLang, "a study", m)
}

func TestDicomReferenceIsNarrowedByDemographics(t *testing.T) {
	s := dicomTestServer(t)
	var masks []string
	for i, c := range []struct{ series, sex, band string }{
		{serKey, "F", "40-44"}, {"dicom/71/1", "F", "45-49"}, {"dicom/72/1", "M", "40-44"}, {"dicom/73/1", "", ""},
	} {
		subject := "S" + string(rune('1'+i))
		scan := phaCT(phantom.Plain(), phantom.Supine)
		scan.meta[dicomMetaSubjectID], scan.meta[metaParent] = subject, path.Dir(c.series)
		scan.store(t, s, "docs", c.series)
		if c.sex != "" {
			demStudy(t, s, c.series, subject, c.sex, c.band)
		}
		masks = append(masks, phaOrgan(t, s, c.series, locate.Spleen).Key)
	}
	ask := func(series, mask, more string) dicomNoveltySet {
		return novSet(t, novAsk(t, s, series, mask, `"sets":["reference"],"referenceCollection":"docs"`+more), noveltyReference)
	}
	set := ask(serKey, masks[0], "")
	if !slices.Equal(set.Masks, []string{masks[1], masks[3]}) || *set.Demographics != (dicomNoveltyDemographics{Filter: noveltyFilterBoth, LeftOut: 1, Unknown: 1}) {
		t.Errorf("%+v %+v", set, set.Demographics)
	}
	set = ask(serKey, masks[0], `,"matchDemographics":false`)
	if len(set.Masks) != 3 || *set.Demographics != (dicomNoveltyDemographics{Filter: noveltyFilterNone, Reason: noveltyFilterOff}) {
		t.Errorf("%+v %+v", set, set.Demographics)
	}
	set = ask("dicom/73/1", masks[3], "")
	if len(set.Masks) != 3 || *set.Demographics != (dicomNoveltyDemographics{Filter: noveltyFilterNone, Reason: noveltyFilterUnknown}) {
		t.Errorf("%+v %+v", set, set.Demographics)
	}
}

func TestDicomDemographicsUnknownWithoutTheSeries(t *testing.T) {
	s := dicomTestServer(t)
	if got := s.demographicsOf(t.Context(), "docs", &dicomMaskInfo{SeriesKey: "dicom/none/1"}); got.known() {
		t.Errorf("%+v", got)
	}
}

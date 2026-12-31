package main

import (
	"strings"
	"testing"

	"mddb/internal/volume"
)

// impHistory counts the versions of a document in its history.
func impHistory(t *testing.T, s *Server, key string) int {
	t.Helper()
	list, err := s.listRevisions("docs", genID("docs", key, "en_US"))
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

// Turning the settings off and importing again leaves no copy of what they
// kept, in the documents, their history or an index.
func TestDicomImportForgetsIdentifiers(t *testing.T) {
	s := impServer(t)
	s.Dicom.KeepIdentifiers, s.Dicom.KeepDescriptions = true, true
	files := [][]byte{impFile(1, dicomElement{0x0008, 0x1030, "LO", "WORDS-STUDY"}, dicomElement{0x0008, 0x103E, "LO", "WORDS-SERIES"})}
	impUpload(t, s, nil, files...)
	impUpload(t, s, nil, files...)
	study := impDoc(t, s, impStudyKey)
	for _, key := range []string{"patientName", "patientId", "patientBirthDate", "description"} {
		if first(study.Meta[key]) == "" {
			t.Fatalf("meta.%s was not kept", key)
		}
	}
	impMeta(t, impDoc(t, s, impSeriesKey), "description", "WORDS-SERIES")
	if n := impHistory(t, s, impStudyKey); n != 2 {
		t.Fatalf("%d versions", n)
	}
	words := []string{"PHANTOM", "phantom", "SECRET-4711", "secret-4711", "1970-01-02", "19700102", "WORDS-", "words-"}

	s.Dicom.KeepIdentifiers = false
	impWant(t, impUpload(t, s, nil, files...), 200)
	noneStored(t, s, words[:6]...)
	if a, b := impHistory(t, s, impStudyKey), impHistory(t, s, impSeriesKey); a != 1 || b != 3 {
		t.Errorf("%d versions of the study, %d of the series", a, b)
	}
	impMeta(t, impDoc(t, s, impSeriesKey), "description", "WORDS-SERIES")

	s.Dicom.KeepDescriptions = false
	impWant(t, impUpload(t, s, nil, files...), 200)
	noneStored(t, s, words...)
	// A history that has none of it is left alone.
	impWant(t, impUpload(t, s, nil, files...), 200)
	if a, b := impHistory(t, s, impStudyKey), impHistory(t, s, impSeriesKey); a != 2 || b != 2 {
		t.Errorf("%d versions of the study, %d of the series", a, b)
	}
}

// A history that could not be removed fails the import, and the next one
// removes it.
func TestDicomImportHistoryStays(t *testing.T) {
	s := impServer(t)
	s.Dicom.KeepIdentifiers = true
	impUpload(t, s, nil, impFile(1))
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs"}}
	id := genID("docs", impStudyKey, "en_US")
	if err := im.dropWithheldHistory(id, false); err != nil || impHistory(t, s, impStudyKey) != 1 {
		t.Errorf("kept on purpose: %v", err)
	}
	s.Dicom.KeepIdentifiers = false
	if err := im.dropWithheldHistory(id, false); err != nil || impHistory(t, s, impStudyKey) != 0 {
		t.Errorf("%v", err)
	}
	closeStorage(t, s, "docs")
	if err := im.dropWithheldHistory(id, false); err == nil {
		t.Errorf("a closed database: %v", err)
	}
}

func TestDicomRecognizable(t *testing.T) {
	said := func(v string) dicomElement { return dicomElement{0x0028, 0x0302, "CS", v} }
	part := func(v string) dicomElement { return dicomElement{0x0018, 0x0015, "CS", v} }
	yes, no, silent := said("YES"), said("NO"), said("")
	for name, c := range map[string]struct {
		files  [][]byte
		caller string
		want   string
	}{
		"nothing said":            {[][]byte{impFile(1, silent, part("CHEST"))}, "", "unknown"},
		"all no":                  {[][]byte{impFile(1, no, part("CHEST")), impFile(2, no, part("CHEST"))}, "", "no"},
		"one yes":                 {[][]byte{impFile(1, no, part("CHEST")), impFile(2, yes, part("CHEST"))}, "", "yes"},
		"one silent":              {[][]byte{impFile(1, no, part("CHEST")), impFile(2, silent, part("CHEST"))}, "", "unknown"},
		"a head":                  {[][]byte{impFile(1, silent, part("HEAD"))}, "", "yes"},
		"a head without features": {[][]byte{impFile(1, no, part("HEAD"))}, "", "unknown"},
		"a head further on":       {[][]byte{impFile(1, silent, part("CHEST")), impFile(2, silent, part("NECK"))}, "", "yes"},
		"a head for the caller":   {[][]byte{impFile(1, silent, part(""))}, "ORBIT", "yes"},
		"no pixels":               {[][]byte{impJPEG(1, silent, part("SKULL"))}, "", "yes"},
	} {
		s := impServer(t)
		impWant(t, impUpload(t, s, map[string]string{"bodyPart": c.caller}, c.files...), 200)
		doc := impDoc(t, s, impSeriesKey)
		if got := strings.Join(doc.Meta["recognizable"], ","); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
		if r, err := s.openVolume("docs", doc.ID); err == nil && volumeRecognizable(&r.manifest) != c.want {
			t.Errorf("%s: the manifest says %s, want %s", name, volumeRecognizable(&r.manifest), c.want)
		} else if err == nil && r.manifest.RecognizableDeclared != (name == "one yes") {
			t.Errorf("%s: declared by a file: %v", name, r.manifest.RecognizableDeclared)
		}
	}

	// The state is that of all imports together, whatever the document says.
	s := impServer(t)
	impWant(t, impUpload(t, s, nil, impFile(1, yes)), 200)
	impWant(t, impUpload(t, s, nil, impFile(2, no)), 200)
	impMeta(t, impDoc(t, s, impSeriesKey), "recognizable", "yes")
	// Also in the document an interrupted import leaves.
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs", subjectID: "S"}, result: &dicomImportResult{}}
	inv, err := im.readDicomHeaders(t.Context(), []dicomFile{impSource(1, impFile(2, no, part("CHEST")), nil)})
	if err != nil {
		t.Fatal(err)
	}
	si := &dicomSeriesImport{im: im, series: inv.studies[0].series[0]}
	si.plan, _, _ = planDicomSeries(si.series)
	if si.collectFacts(&volume.Manifest{Recognizable: volume.StatedYes}); si.facts.recognizable != "yes" {
		t.Errorf("while importing: %s", si.facts.recognizable)
	}
	impWant(t, impUpload(t, s, map[string]string{"meta": `{"recognizable":"no"}`}, impFile(3)), 400)
}

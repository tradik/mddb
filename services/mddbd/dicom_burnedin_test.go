package main

import (
	"errors"
	"testing"

	"mddb/internal/volume"
)

func TestDicomBurnedInPolicy(t *testing.T) {
	yes, unknown := dicomBurnedInYesWarning, dicomBurnedInUnknownWarning
	for _, c := range []struct {
		policy  dicomBurnedInPolicy
		state   string
		want    string
		refused bool
		warning string
	}{
		{dicomBurnedInFlagged, "yes", "yes", true, yes},
		{dicomBurnedInFlagged, "unknown", "unknown", false, unknown},
		{dicomBurnedInFlagged, "no", "no", false, ""},
		{dicomBurnedInStrict, "yes", "yes", true, yes},
		{dicomBurnedInStrict, "unknown", "unknown", true, unknown},
		{dicomBurnedInStrict, "", "unknown", true, unknown},
		{dicomBurnedInStrict, "no", "no", false, ""},
		{dicomBurnedInAllow, "yes", "yes", false, ""},
		{dicomBurnedInAllow, "garbage", "unknown", false, ""},
		// A server that was never configured behaves as flagged.
		{"", "yes", "yes", true, yes},
		{"", "", "unknown", false, unknown},
	} {
		want := dicomBurnedInDecision{State: c.want, Refused: c.refused, Warning: c.warning}
		if got := c.policy.decide(c.state); got != want {
			t.Errorf("%q on %q: %+v, want %+v", c.policy, c.state, got, want)
		}
	}
}

// The state of a picture is that of the picture, whatever happens around it:
// another import of the series at the same time, or a changed document.
func TestDicomBurnedInIsDecidedByTheManifest(t *testing.T) {
	s := impServer(t)
	flagged, clean := dicomElement{0x0028, 0x0301, "CS", "YES"}, dicomElement{0x0028, 0x0301, "CS", "NO"}
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs", subjectID: "S"}, result: &dicomImportResult{}}
	source := impSource(1, impFile(2, flagged), func() {
		impWant(t, impUpload(t, s, map[string]string{"subjectId": "S"}, impFile(1, clean)), 200)
	})
	inv, err := im.readDicomHeaders(t.Context(), []dicomFile{source})
	if err != nil {
		t.Fatal(err)
	}
	if err := im.importStudy(t.Context(), inv.studies[0]); err != nil {
		t.Fatal(err)
	}
	states := func(want ...string) {
		t.Helper()
		for i, state := range want {
			res, err := s.dicomImage(t.Context(), &dicomImageRequest{Collection: "docs", Key: impSeriesKey, Index: i, MaxSize: 1024})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Info.BurnedIn; got != state {
				t.Errorf("slice %d: %s, want %s", i, got, state)
			}
			_, err = s.attachDicomImage(t.Context(), res)
			var refused *dicomError
			if errors.As(err, &refused) != (state == "yes") {
				t.Errorf("slice %d, which is %s: %v", i, state, err)
			}
		}
	}
	states("no", "yes")

	// The next import puts the document right.
	impWant(t, impUpload(t, s, map[string]string{"subjectId": "S"}, impFile(3, dicomElement{0x0028, 0x0301, "CS", ""})), 200)
	doc := impDoc(t, s, impSeriesKey)
	impMeta(t, doc, "burnedIn", "yes")
	doc.Meta["burnedIn"] = []string{"no"}
	addTestDoc(t, s, "docs", impSeriesKey, "en_US", doc.ContentMD, doc.Meta)
	states("no", "yes", "unknown")
	if got := slicesBurnedIn([]volume.Slice{{BurnedIn: "no"}, {}}); got != "unknown" {
		t.Errorf("no and not stated: %s", got)
	}
}

// Whether values are Hounsfield units is decided the same way.
func TestDicomCalibrationIsDecidedByTheManifest(t *testing.T) {
	s := impServer(t)
	plain := []dicomElement{{0x0028, 0x1052, "DS", ""}, {0x0028, 0x1053, "DS", ""}}
	impWant(t, impUpload(t, s, nil, impFile(1, plain...)), 200)
	doc := impDoc(t, s, impSeriesKey)
	impMeta(t, doc, "calibrated", "false")
	doc.Meta["calibrated"] = []string{"true"}
	addTestDoc(t, s, "docs", impSeriesKey, "en_US", doc.ContentMD, doc.Meta)
	series, err := s.openDicomSeries(t.Context(), "docs", impSeriesKey)
	if err != nil || series.unit() != "" {
		t.Errorf("%v, unit %q", err, series.unit())
	}
	// One uncalibrated slice of an earlier import is enough, also when the
	// document has been changed since.
	impWant(t, impUpload(t, s, nil, impFile(2)), 200)
	impMeta(t, impDoc(t, s, impSeriesKey), "calibrated", "false")
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	impMeta(t, impDoc(t, s, impSeriesKey), "calibrated", "true")
}

// A comparison leaves out a series whose pixels are not in HU, whatever its
// document says.
func TestDicomCompareChecksTheStoredCalibration(t *testing.T) {
	s := dicomTestServer(t)
	keys := cmpHistory(t, s, 20, 21)
	w, err := s.newVolumeWriter(cmpCollection, genID(cmpCollection, keys[1], dicomDocumentLang), cmpHeader(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.writeSlice(volumeSliceAt(0), cmpSoftSlice(21)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
	r := cmpResult(t, s, "")
	if len(r.Summary.LeftOut) != 1 || r.Summary.LeftOut[0].SeriesKey != keys[1] || len(r.Points[1].Measures) != 0 {
		t.Errorf("%+v", r.Summary)
	}
}

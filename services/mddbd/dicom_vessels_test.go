package main

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"mddb/internal/segment"
	"mddb/internal/vessels"
)

// The drawn trunk has an aorta with contrast agent and no branches.
func TestDicomVesselsOfTheDrawnTrunk(t *testing.T) {
	s := trunkServer(t)
	s3StoreMask(t, s, "docs", trunkAfter, "Left kidney", func(slice, row, col int) bool {
		return slice > 60 && slice < 70 && row > 40 && row < 44 && col > 50 && col < 54
	})
	const pair = `"beforeKey":"` + trunkBefore + `","afterKey":"` + trunkAfter + `"`
	v := anaAsk[dicomVesselsAnswer](t, s, "vessels", `"key":"`+trunkAfter+`","storeMasks":true`)
	if !v.SpineUsed || !reflect.DeepEqual(v.OrgansUsed, []string{"leftKidney"}) || v.StudyDate != "2025-01-09" || v.Disclaimer != dicomAnalysisDisclaimer || v.Masks == nil {
		t.Fatalf("%+v", v)
	}
	if v.Vessels.Contrast.State == vessels.StateNone || v.Vessels.Contrast.Statement == "" || len(v.Vessels.Systems) != 3 || len(v.Vessels.Systems[0].Segments) == 0 {
		t.Errorf("%+v", v.Vessels)
	}
	first := anaAsk[dicomVesselsComparison](t, s, "vessels/compare", pair)
	if first.Comparison.Options.IntervalDays == 0 || first.BeforeDate != "2024-01-10" {
		t.Errorf("%+v", first)
	}
	onlyStored(t, func() {
		if again := anaAsk[dicomVesselsComparison](t, s, "vessels/compare", pair); !reflect.DeepEqual(again, first) {
			t.Error("a comparison of stored results differs from the first one")
		}
	})
	drawnTrunk{fat: 25, plain: true}.store(t, s, trunkPlain, "2025-06-10", "S7")
	plain := anaAsk[dicomVesselsAnswer](t, s, "vessels", `"key":"`+trunkPlain+`"`)
	if p := plain.Vessels; p.Contrast.State != vessels.StateNone || p.TreeAvailable || p.TreeReason != vessels.ReasonNoContrast || p.TreeStatement == "" || plain.Masks != nil {
		t.Errorf("%+v", p)
	}
	body := anaRefused(t, anaCall(t, s, "vessels/compare", `"beforeKey":"`+trunkAfter+`","afterKey":"`+trunkPlain+`"`), http.StatusConflict, "phase")
	if text := body["error"].(string); !strings.HasPrefix(text, "the two series are not at the same phase") {
		t.Error(text)
	}
}

// Every mask has a key by what it shows, and the masks of before go.
func TestDicomVesselsMasks(t *testing.T) {
	s := bellyServer(t)
	defer fullResults(t, 0)()
	analyseVessels = func(_ context.Context, in vessels.Input, o vessels.Options) (*vessels.Vessels, error) {
		if in.Aorta != nil {
			t.Errorf("%+v", o)
		}
		v := fullVessels(true)
		mask := func(slice int) *segment.Mask {
			m, _ := segment.NewMask(in.Series.Dims)
			m.Add(slice, segment.Run{Row: 10, Start: 10, End: 14})
			return m
		}
		if o.MaxGapMm != 0 {
			return v, nil
		}
		for i := range v.Systems {
			v.Systems[i].Mask = mask(10 + i)
		}
		v.VenaCava.Mask, v.CalciumMask, v.PlacesToReview[1].Mask = mask(20), mask(21), mask(22)
		return v, nil
	}
	const key = `"key":"` + bellyBefore + `","storeMasks":true`
	at := bellyBefore + "/masks/analysis-vessels-"
	got := anaAsk[dicomVesselsAnswer](t, s, "vessels", key).Masks
	if want := (&dicomVesselsMasks{at + "arterial", at + "venous", at + "portal", at + "cava", at + "calcium", []dicomWallMask{{1, at + "place-2"}}}); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	m, err := s.loadDicomMask(t.Context(), "docs", at+"place-2")
	if err != nil || m.Method != dicomMaskOfVessels || m.Label != "Calcium around much of the wall, vessel without a name" {
		t.Errorf("%+v %v", m, err)
	}
	got = anaAsk[dicomVesselsAnswer](t, s, "vessels", key+`,"options":{"maxGapMm":20}`).Masks
	left, err := s.dicomMasksOf("docs", bellyBefore)
	if err != nil || !reflect.DeepEqual(got, &dicomVesselsMasks{Places: []dicomWallMask{}}) || len(left) != 0 {
		t.Errorf("%+v, %d left, %v", got, len(left), err)
	}
}

func TestPartsFit(t *testing.T) {
	m, err := segment.NewMask(segment.Dims{Slices: 1500, Rows: 1024, Columns: 1024})
	if err != nil {
		t.Fatal(err)
	}
	empty := &dicomNewMask{mask: m}
	if err := partsFit([]*dicomNewMask{{}, empty}); err != nil {
		t.Error(err)
	}
	all, _ := segment.NewMask(m.Dims())
	for _, slice := range []int{0, 1499} {
		all.Add(slice, segment.Run{Row: 0, Start: 0, End: 1})
	}
	if err := partsFit([]*dicomNewMask{{mask: all}, {mask: all}}); err != errDicomPartsTooLarge {
		t.Error(err)
	}
}

func TestReportHasTheVessels(t *testing.T) {
	text := strings.Join(reportVessels(fullVessels(true)).Notes, "\n")
	wants(t, text, "The scan is in the arterial phase.", "Arteries: 3 segments were followed.", "Not measured, vessel without a name: The lumen becomes thinner", "The outline of the vena cava is an approximation.",
		"Number of arteries found", "To review, left renal artery, 10 mm from its beginning, narrower part: The diameter is less there. Diameter below that of the vessel before and behind: 60 %", ", limit 50. Clarity in the pictures: 0.8",
		"Warning: a warning", "Limit: An empty list of places")
	without := vesselsWithout(50)
	without.VenaCava = nil
	section := reportVessels(without)
	wants(t, strings.Join(section.Notes, "\n"), "No branches were followed. The blood holds no contrast agent.", "The vena cava does not show.", dicomNothingMarked)
	for _, m := range section.Measures {
		if m.At != "" && m.At != "aorta" {
			t.Errorf("%+v", m)
		}
	}
	for name, want := range map[string]string{vessels.NameCommonIliac + "Right": "right common iliac artery", vessels.NamePortalVein: "portal vein", "unknown": "unknown"} {
		if got := vesselWords(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestVesselsOverTime(t *testing.T) {
	change := func(before, after *vessels.Vessels) dicomReportChange {
		c := newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
		vesselsBetween(before, after, &c)
		return c
	}
	c := change(fullVessels(false), fullVessels(true))
	flagged := map[string]bool{}
	for _, d := range c.Differences {
		flagged[joinWords(d.Name, d.At)] = d.Flagged
	}
	for name, want := range map[string]bool{
		"vesselCalciumMm3": true, "vesselOriginMm, left renal artery": true, "vesselNarrowestPercent, left renal artery": true, "vesselCalciumMm3, left renal artery": true,
		"vesselCalibreMm, left renal artery, 15 mm from its beginning": true,
	} {
		if got, ok := flagged[name]; !ok || got != want {
			t.Errorf("%s: %v %v in %v", name, got, ok, flagged)
		}
	}
	wants(t, strings.Join(c.Limits, "\n"), "Right renal artery: found at the earlier of the two dates only. The difference may be due to the scan.", "Coeliac trunk: found at the later")
	if _, there := flagged["vesselCalciumMm3, aorta"]; there {
		t.Error("the aorta has a section of its own")
	}
	if c = change(vesselsWithout(10), vesselsWithout(200)); len(c.Differences) != 1 || !c.Differences[0].Flagged {
		t.Errorf("%+v", c)
	}
	wants(t, strings.Join(c.Limits, "\n"), "only calcium is compared")
	c = change(vesselsWithout(10), fullVessels(true))
	wants(t, strings.Join(c.Limits, "\n"), "The two dates are not compared: the two series are not at the same phase")

	d := dicomReportDate{}
	vesselsAtDate(fullVessels(true), &d)
	if m := measureAt(&d, "vesselOriginMm", "left renal artery"); m.Value != 3.5 || len(d.ToReview) != 2 || d.Limits[0] != "The scan is in the arterial phase." {
		t.Errorf("%+v", d)
	}
	if names, reason := vesselsTrends([]any{vesselsWithout(1), fullVessels(true)}); names != nil || reason == "" {
		t.Errorf("%v %q", names, reason)
	}
	if names, reason := vesselsTrends([]any{fullVessels(false), fullVessels(true)}); len(names) != 2 || reason != "" {
		t.Errorf("%v %q", names, reason)
	}
}

func TestDicomVesselsRefusals(t *testing.T) {
	s := bellyServer(t)
	defer fullResults(t, 0)()
	key := `"key":"` + bellyBefore + `"`
	anaRefused(t, anaCall(t, s, "vessels", `"key":""`), http.StatusBadRequest, "")
	anaRefused(t, anaCall(t, s, "vessels", `"key":"dicom/none/1"`), http.StatusNotFound, "")
	for _, pair := range [][2]string{{"dicom/none/1", bellyAfter}, {bellyAfter, bellyBefore}} {
		if rec := anaCall(t, s, "vessels/compare", `"beforeKey":"`+pair[0]+`","afterKey":"`+pair[1]+`"`); rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	}
	reader := &Permission{Username: "nobby", Collection: "docs", Read: true}
	for _, p := range []*Permission{reader, {Username: "nobby", Collection: "*"}} {
		if err := s.AuthManager.SetPermission(p); err != nil {
			t.Fatal(err)
		}
	}
	rec := owuiCall(s, &JWTClaims{Username: "nobby"}, http.MethodPost, "/v1/dicom/vessels", strings.NewReader(`{"collection":"docs",`+key+`,"storeMasks":true}`), map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusForbidden {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := s.measureVessels(ended, "docs", bellyBefore, vessels.Options{}, false); err == nil {
		t.Error("measured for a request that is over")
	}
	large := &vessels.Refusal{Reason: vessels.ReasonTooLarge, Message: "large"}
	analyseVessels = func(context.Context, vessels.Input, vessels.Options) (*vessels.Vessels, error) { return nil, large }
	anaRefused(t, anaCall(t, s, "vessels", key+`,"options":{"maxGapMm":5}`), http.StatusRequestEntityTooLarge, vessels.ReasonTooLarge)
	analyseVessels = vessels.Analyse
	body := anaRefused(t, anaCall(t, s, "vessels", key+`,"options":{"maxGapMm":-1}`), http.StatusBadRequest, "")
	if text := body["error"].(string); !strings.HasPrefix(text, "maxGapMm must") {
		t.Error(text)
	}
}

package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/bowel"
	"mddb/internal/wall"
)

// outputWallCases are the calls of the tools for the wall, the bowel and the
// vessels, for the check of their output schemas.
func outputWallCases() map[string][]outputCase {
	prepare := func(t *testing.T, s *Server) func() {
		undoTrunk, undoResults := outputTrunk(t, s), fullResults(t, drawnTrunk{fat: 15}.series().header.Cols)
		return func() { undoResults(); undoTrunk() }
	}
	cases := map[string][]outputCase{}
	for _, tool := range []string{"dicom_wall", "dicom_bowel", "dicom_vessels", "dicom_appendix", "dicom_entheses"} {
		for _, key := range []string{trunkBefore, trunkAfter} {
			cases[tool] = append(cases[tool], outputCase{name: "all fields of " + key, args: map[string]any{"collection": "docs", "key": key, "full": true}, prepare: prepare})
		}
		cases[tool+"_compare"] = []outputCase{{name: "all fields", args: map[string]any{"collection": "docs", "beforeKey": trunkBefore, "afterKey": trunkAfter, "full": true}, prepare: prepare}}
	}
	cases["dicom_vessels"] = append(cases["dicom_vessels"], outputCase{name: "without contrast agent", args: map[string]any{
		"collection": "docs", "key": trunkAfter, "options": map[string]any{"maxSliceMm": plainVessels},
	}, prepare: prepare})
	cases["dicom_report"] = []outputCase{{name: "wall, bowel, vessels, appendix and attachments", args: map[string]any{"collection": "docs", "study": "dicom/72", "deidentify": false, "measureMissing": true}, prepare: func(t *testing.T, s *Server) func() {
		undo := prepare(t, s)
		decidedPlace(t, s)
		return undo
	}}}
	return cases
}

func wants(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("no %q in %s", part, text)
		}
	}
}

func TestReportHasTheWallAndTheBowel(t *testing.T) {
	s := bellyServer(t)
	defer fullResults(t, 0)()
	early := drawnBelly{drawnTrunk: drawnTrunk{fat: 40}}.series().header.Cols
	defer fullResults(t, early)() // the same for both dates: the later one is told by its series
	report := func(more string) string {
		t.Helper()
		rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/82&measureMissing=true"+more, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	r := mskDecode[dicomReport](t, owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/report?collection=docs&study=dicom/82&measureMissing=true", nil, nil), http.StatusOK)
	if r.Wall == nil || r.Bowel == nil || len(r.Wall.OverTime.Dates) != 2 || len(r.Bowel.OverTime.Changes) != 1 || r.Bowel.OverTime.TrendNote == "" {
		t.Fatalf("%+v %+v", r.Wall, r.Bowel)
	}
	text := report("&format=text")
	wants(t, text, "\nAbdominal wall\n", "\nBowel\n", "To review, ", "Clarity in the pictures: 0.6 of 1, no probability.", "Limit: An empty list does not mean that there is no hernia.",
		"Not assessed, wall from 1:54 to 12:59 on the clock seen from the feet, over 50 mm of height: the body reaches beyond the scanned field.", "Followed: 60 % of what may be bowel, at most 65 %.",
		"Limit: Inflammation is not assessed.", "At 1 places the layer cannot be followed", "1 pockets of gas show no wall")
	for _, name := range []string{"possibleWallDefect", "largeBowelLike", "lowerLeft", "openingWidthMm: ", "midlineAtUmbilicus"} {
		if strings.Contains(text[:strings.Index(text, "Glossary.")], name) {
			t.Errorf("%q is in the text", name)
		}
	}
	if text := report("&deidentify=true"); strings.Contains(text, bellyAfter) || strings.Contains(text, "2025-01-09") {
		t.Error("a report without identifiers names the series or the date")
	}
}

func TestWallOverTime(t *testing.T) {
	c := newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
	wallBetween(fullWall(false), fullWall(true), &c)
	flagged := map[string]bool{}
	for _, d := range c.Differences {
		flagged[d.Name] = d.Flagged
		if d.PerYear == nil || d.Beyond == nil {
			t.Errorf("%+v", d)
		}
	}
	if !flagged["openingWidthMm"] || !flagged["protrusionMl"] || flagged["midlineWidestMm"] || flagged["separationWidthMm"] || flagged["separationLengthMm"] || len(flagged) != 5 {
		t.Errorf("%v", flagged)
	}
	wants(t, strings.Join(c.Limits, "\n"), "matched by the vertebrae", "The slices differ by 2.0 mm",
		"Left groin, possible protrusion in the groin: found at the earlier of the two dates only.",
		"Opening of the diaphragm for the oesophagus, T11, possible protrusion above the diaphragm: found at the later of the two dates only. The difference may be due to the scan.")

	d := dicomReportDate{}
	wallAtDate(fullWall(true), &d)
	if m := measureAt(&d, "openingWidthMm", "midline at the umbilicus, L4"); m.Value != 27 || len(d.ToReview) != 3 || !slices.Contains(d.Limits, "a warning") {
		t.Errorf("%+v", d)
	}
	// A wide part of the midline is a place to review of its own.
	wide := &wall.Wall{PlacesToReview: fullWall(false).PlacesToReview[2:]}
	notes := strings.Join(reportWall(wide).Notes, "\n")
	wants(t, notes, dicomToReview+"midline above the umbilicus, L3, rectus muscles farther apart than the reference: ", "Largest distance between the rectus muscles in this part: 26 mm +/- 3.")
	if strings.Contains(notes, dicomNothingMarked) {
		t.Error(notes)
	}
	// A result in which nothing was looked at says so for every part.
	empty := &wall.Wall{Midline: wall.Midline{Reason: "a"}, Groin: wall.Groin{Reason: "b"}, Hiatus: wall.Hiatus{Reason: "c"}}
	text := strings.Join(reportWall(empty).Notes, "\n")
	wants(t, text, dicomNothingMarked, "Not assessed, the distance between the rectus muscles: a.", "Not assessed, the groins: b.", "Not assessed, the opening of the diaphragm for the oesophagus: c.")
	for _, m := range reportWall(empty).Measures {
		if strings.HasPrefix(m.Name, "midline") || strings.HasPrefix(m.Name, "groin") || strings.HasPrefix(m.Name, "hiatus") {
			t.Errorf("%+v was not measured", m)
		}
	}
	if names, _ := wallTrends(nil); !slices.Equal(names, []string{"midlineWidestMm"}) {
		t.Errorf("%v", names)
	}
	noMatch(t, dicomAnalysisWall, empty)
}

func noMatch(t *testing.T, kind string, result any) {
	t.Helper()
	c := newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
	dicomAnalysisHistories[kind].change(result, result, &c)
	if len(c.Limits) == 0 || !strings.HasPrefix(c.Limits[0], "The two dates are not compared: ") || strings.Contains(c.Limits[0], kind+": ") {
		t.Errorf("%s: %v", kind, c.Limits)
	}
}

func TestBowelOverTime(t *testing.T) {
	c := newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
	bowelBetween(fullBowel(false), fullBowel(true), &c)
	found := map[string]*dicomReportDifference{}
	for i := range c.Differences {
		found[c.Differences[i].Name] = &c.Differences[i]
	}
	// The gas differs by more than its error, and that is no finding.
	if d := found["bowelGasMl"]; d.Flagged || d.PerYear != nil || d.Beyond == nil || !*d.Beyond {
		t.Errorf("%+v", d)
	}
	if d := found["gasFluidLevels"]; d.Beyond != nil || d.Flagged {
		t.Errorf("levels in another position: %+v", d)
	}
	for _, name := range []string{"bowelOutpouchings", "bowelCalibreRatio"} {
		if d := found[name]; d == nil || !d.Flagged {
			t.Errorf("%s: %+v", name, d)
		}
	}
	if len(c.Flagged) != 2 {
		t.Errorf("%v", c.Flagged)
	}
	wants(t, strings.Join(c.Limits, "\n"), "Some differences are not held against their error: the person lay in another position", "Part like small bowel: found at the later of the two dates only. The difference may be due to the content of the bowel",
		"abrupt change of the calibre: found at the later of the two dates only", "change from hour to hour")

	d := dicomReportDate{}
	bowelAtDate(fullBowel(true), &d)
	if m := measureAt(&d, "bowelOutpouchings", "lower left of the abdomen"); m.Value != 13 || len(d.ToReview) != 3 || !strings.HasPrefix(d.Limits[0], "Followed: 60 %") {
		t.Errorf("%+v", d)
	}
	// A place that is there at the earlier date only.
	before, only := fullBowel(true), fullBowel(false)
	c = newReportChange("2024-01-10", "2025-01-09", "2025-01-09")
	bowelBetween(before, only, &c)
	wants(t, strings.Join(c.Limits, "\n"), "abrupt change of the calibre: found at the earlier of the two dates only")
	noMatch(t, dicomAnalysisBowel, &bowel.Bowel{})
}

// The short forms name all that was not looked at, and hold no outlines.
func TestDicomWallToolsAnswerInShort(t *testing.T) {
	s := bellyServer(t)
	for _, tool := range []string{"dicom_wall", "dicom_bowel", "dicom_vessels", "dicom_appendix", "dicom_entheses"} {
		short, full := anaTool(t, s, tool, map[string]any{"key": bellyAfter}), anaTool(t, s, tool, map[string]any{"key": bellyAfter, "full": true})
		if text := string(mustJSON(short)); len(text) > 12<<10 || short["full"] != nil || full["full"] == nil || strings.Contains(text, `"contour"`) || strings.Contains(text, `"centreline"`) {
			t.Errorf("%s: %d bytes in short", tool, len(text))
		}
		part, _ := short[strings.TrimPrefix(tool, "dicom_")].(map[string]any)
		for _, name := range []string{"placesToReview", "limits", "warnings"} {
			if part[name] == nil {
				t.Errorf("%s has no %s", tool, name)
			}
		}
		got := anaTool(t, s, tool+"_compare", map[string]any{"beforeKey": bellyBefore, "afterKey": bellyAfter})
		if got["comparison"] == nil || got["beforeDate"] != "2024-01-10" {
			t.Errorf("%s: %v", tool, got)
		}
	}
	for tool := range outputWallCases() {
		if tool == "dicom_report" {
			continue
		}
		args := map[string]any{"collection": "docs", "key": "dicom/none/1", "beforeKey": "dicom/none/1", "afterKey": bellyAfter}
		res, _ := mcpCallAs(s, &JWTClaims{Username: "alice"}, tool, args)["result"].(map[string]any)
		if got, _ := res["structuredContent"].(map[string]any); res["isError"] != true || got["status"] != http.StatusNotFound {
			t.Errorf("%s: %v", tool, res)
		}
	}
}

func TestBriefOfAWallNobodyMeasured(t *testing.T) {
	if b := newDicomWallBrief(&wall.Wall{}); b.Midline.Widest != nil || b.Midline.WidestAt != nil || b.Groin.LeftCalibreMm != nil || b.Umbilicus.Found {
		t.Errorf("%+v", b)
	}
	if c := briefWallChanges(&wall.Comparison{}); c.Midline != nil {
		t.Errorf("%+v", c)
	}
}

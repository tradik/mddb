package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/vessels"
	"mddb/internal/volume"
)

// coarseAllowed lets the drawn scans, which have large voxels, be reduced.
func coarseAllowed(t *testing.T) {
	t.Helper()
	before := dicomReducedMm
	dicomReducedMm = 4
	t.Cleanup(func() { dicomReducedMm = before })
}

// limitJust sets the limit below what an analysis of all voxels takes.
func limitJust[R any](t *testing.T, s *Server, a dicomAnalyser[R]) {
	t.Helper()
	err := s.readDicomSeries(t.Context(), "docs", trunkBefore, func(d *dicomSeries) error {
		in, err := s.newDicomAnalysisInput(d, "docs", dicomMeta{})
		if err == nil {
			s.Dicom.MaxAnalysisBytes = a.bytes(in) + in.readingBytes() - 1<<10
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDicomBodyAtReducedResolution(t *testing.T) {
	s := trunkServer(t)
	coarseAllowed(t)
	anaAsk[dicomSpineAnswer](t, s, "spine", `"key":"`+trunkBefore+`"`) // which names the level
	whole := anaAsk[dicomBodyAnswer](t, s, "body", `"key":"`+trunkBefore+`"`)
	if whole.Body.ReducedResolution != nil {
		t.Fatal("reduced without need")
	}
	limitJust(t, s, dicomBodyAnalyser(bodycomp.Options{}))
	small := anaAsk[dicomBodyAnswer](t, s, "body", `"key":"`+trunkBefore+`","storeMasks":true`)
	r := small.Body.ReducedResolution
	if r == nil || r.FactorInPlane != 2 || r.FactorSlices != 1 || r.VoxelMm != (segment.VoxelMm{Slice: 3, Row: 4, Column: 4}) ||
		r.Limit.Setting != dicomMaxAnalysisBytesEnv || r.Limit.LimitBytes != s.Dicom.MaxAnalysisBytes || r.Limit.NeededBytes <= r.Limit.LimitBytes {
		t.Fatalf("%+v", r)
	}
	if w := small.Body.Warnings[0]; !strings.HasPrefix(w, "Measured at reduced resolution because of the size of the series") || strings.Contains(w, "MDDB_") {
		t.Error(w)
	}
	a, b := whole.Body, small.Body
	if a.Reference.Slice != b.Reference.Slice || !near(a.Totals.BodyMl.Value, b.Totals.BodyMl.Value, a.Totals.BodyMl.Value/20) {
		t.Errorf("slice %d, %d; body %v, %v", a.Reference.Slice, b.Reference.Slice, a.Totals.BodyMl.Value, b.Totals.BodyMl.Value)
	}
	// The masks are in the voxels of the series.
	mask, err := s.loadDicomMask(t.Context(), "docs", small.Masks[bodycomp.ClassSubcutaneous])
	if err != nil {
		t.Fatal(err)
	}
	box, _ := mask.Mask.Bounds()
	if n := box.Columns.End - box.Columns.Start; n < 104 || n > 114 { // 220 mm of 2 mm
		t.Errorf("the mask is %d columns wide", n)
	}
	// Another limit than before: the stored result of a smaller volume is made again.
	s.Dicom.MaxAnalysisBytes = dicomDefaultMaxBytes
	dicomAnalyses.forget("")
	if again := anaAsk[dicomBodyAnswer](t, s, "body", `"key":"`+trunkBefore+`"`); again.Body.ReducedResolution != nil {
		t.Error("the result of the smaller volume is used after the limit was raised")
	}
}

func TestDicomSpineAndAortaAtReducedResolution(t *testing.T) {
	s := trunkServer(t)
	coarseAllowed(t)
	q := `"key":"` + trunkBefore + `"`
	whole := anaAsk[dicomSpineAnswer](t, s, "spine", q)
	dicomAnalyses.forget("")
	deleteTestAnalyses(t, s, trunkBefore)
	limit := func(most int64) { s.Dicom.MaxAnalysisBytes = most }
	limit(64<<20 + 600<<10) // the package holds 64 MiB itself
	small := anaAsk[dicomSpineAnswer](t, s, "spine", q)
	if r := small.Spine.ReducedResolution; r == nil || r.FactorInPlane != 2 || !strings.Contains(small.Spine.Warnings[0], "their precision is that of these voxels") {
		t.Fatalf("%+v %v", r, small.Spine.Warnings)
	}
	find := func(sp *spine.Spine, label string) *spine.Vertebra {
		for i := range sp.Vertebrae {
			if sp.Vertebrae[i].Label == label {
				return &sp.Vertebrae[i]
			}
		}
		t.Fatalf("no %s", label)
		return nil
	}
	a, b := find(whole.Spine, "L3"), find(small.Spine, "L3")
	for _, off := range []float64{
		a.Centre.Voxel.Slice - b.Centre.Voxel.Slice, a.Centre.Voxel.Row - b.Centre.Voxel.Row, a.Centre.Voxel.Column - b.Centre.Voxel.Column,
		float64(a.Box.Columns.Start-b.Box.Columns.Start) / 2, float64(a.Box.Rows.End-b.Box.Rows.End) / 2,
		(a.Centre.Mm[0] - b.Centre.Mm[0]) / 2, (a.Centre.Mm[1] - b.Centre.Mm[1]) / 2,
	} {
		if !near(off, 0, 1.5) {
			t.Errorf("L3 lies at %+v %+v, and at reduced resolution at %+v %+v", a.Centre, a.Box, b.Centre, b.Box)
			break
		}
	}
	pair := anaCall(t, s, "spine/compare", trunkPair)
	if text := pair.Body.String(); pair.Code != http.StatusOK || !strings.Contains(text, `"beforeReducedResolution"`) || !strings.Contains(text, `"afterReducedResolution"`) {
		t.Errorf("%d %.300s", pair.Code, text)
	}
	pairOf := &dicomPairAnswer{BeforeReduced: small.Spine.ReducedResolution, AfterReduced: small.Spine.ReducedResolution}
	if notes := pairOf.noted([]string{"last"}); len(notes) != 3 || !strings.HasPrefix(notes[0], "The earlier series: Measured at") || !strings.HasPrefix(notes[1], "The later series: Measured at") || notes[2] != "last" {
		t.Errorf("%q", notes)
	}
	limit(128<<20 + 500<<10)
	if vessel := anaAsk[dicomAortaAnswer](t, s, "aorta", q); vessel.Aorta.ReducedResolution == nil || !near(vessel.Aorta.Summary.MaxMm, 22, 3) {
		t.Errorf("%+v", vessel.Aorta.Summary)
	}
}

// deleteTestAnalyses removes the stored results of a series.
func deleteTestAnalyses(t *testing.T, s *Server, key string) {
	t.Helper()
	doc, err := s.loadDicomSeriesDoc(t.Context(), "docs", key)
	if err != nil {
		t.Fatal(err)
	}
	s.deleteAnalysesOf("docs", doc)
}

func TestDicomTooLargeEvenReduced(t *testing.T) {
	s := trunkServer(t)
	for _, most := range []int64{1000, 1 << 20} {
		s.Dicom.MaxAnalysisBytes = most
		tooLargeFor(t, s, most)
	}
	coarseAllowed(t)
	_, _, err := measureTrunk(t, s, dicomVesselsAnalyser(vessels.Options{}, &dicomVesselsKnown{}))
	if refused, ok := errors.AsType[*dicomError](err); !ok || refused.status != http.StatusRequestEntityTooLarge || !strings.Contains(refused.message, "not made at reduced resolution") {
		t.Errorf("the vessels: %v", err)
	}
}

func tooLargeFor(t *testing.T, s *Server, most int64) {
	t.Helper()
	for _, path := range trunkAnalyses {
		body := anaRefused(t, anaCall(t, s, path, `"key":"`+trunkBefore+`"`), http.StatusRequestEntityTooLarge, "tooLarge")
		limit, _ := body["limit"].(map[string]any)
		text, _ := body["operator"].(string)
		if limit["setting"] != dicomMaxAnalysisBytesEnv || limit["limitBytes"] != float64(most) || !(limit["neededBytes"].(float64) > float64(most)) ||
			!strings.HasPrefix(text, fmt.Sprintf("MDDB_DICOM_MAX_ANALYSIS_BYTES is %d (%d MiB) and all voxels of this series need ", most, most>>20)) {
			t.Errorf("%s: %v", path, body)
		}
		if message := body["message"].(string); !strings.Contains(message, "even at reduced resolution") || strings.Contains(message, "MDDB_") {
			t.Errorf("%s: %s", path, message)
		}
	}
}

func measureTrunk[R any](t *testing.T, s *Server, a dicomAnalyser[R]) (result *R, masks []*dicomNewMask, err error) {
	t.Helper()
	memory := &dicomMemory{}
	defer memory.release()
	outer := s.readDicomSeries(t.Context(), "docs", trunkBefore, func(d *dicomSeries) error {
		in, err2 := s.newDicomAnalysisInput(d, "docs", dicomMeta{dicomMetaSliceThickness: {"3"}})
		if err2 == nil {
			organ, _ := segment.NewMask(in.volume.Dims)
			in.organs = map[locate.Organ]*segment.Mask{locate.Liver: organ}
			result, masks, err = measureDicom(t.Context(), in, a, memory, true)
		}
		return err2
	})
	if outer != nil {
		t.Fatal(outer)
	}
	return result, masks, err
}

// TestMeasureInSteps drives the choice of the voxels with an analysis that takes as
// much memory as it is told.
func TestDicomMeasureInSteps(t *testing.T) {
	s := trunkServer(t)
	dicomReducedMmBefore := dicomReducedMm
	dicomReducedMm = 6
	defer func() { dicomReducedMm = dicomReducedMmBefore }()
	s.Dicom.MaxAnalysisBytes = 100 << 20
	var tried [][2]int
	var allowed []int64
	need := func(in *dicomAnalysisInput) int64 { return 0 }
	var other func(in *dicomAnalysisInput) error
	fake := dicomSpineAnalyser(spine.Options{})
	fake.bytes = func(*dicomAnalysisInput) int64 { return 1 << 20 }
	fake.run = func(_ context.Context, in *dicomAnalysisInput) (*spine.Spine, []*dicomNewMask, error) {
		tried, allowed = append(tried, [2]int{in.reduce.InPlane, in.reduce.Slices}), append(allowed, in.maxBytes)
		if organ := in.organs[locate.Liver]; organ.Dims() != in.volume.Dims {
			t.Errorf("an organ of %v in %v", organ.Dims(), in.volume.Dims)
		}
		if n := need(in); n > in.maxBytes {
			return nil, nil, &spine.Refusal{Reason: spine.ReasonTooLarge, NeedBytes: n}
		}
		if other != nil {
			if err := other(in); err != nil {
				return nil, nil, err
			}
		}
		mask, _ := segment.NewMask(in.volume.Dims)
		mask.Add(1, segment.Run{Row: 2, Start: 3, End: 4})
		empty, _ := segment.NewMask(in.volume.Dims)
		return &spine.Spine{}, []*dicomNewMask{newDicomPart("m", "a", "a", mask, dicomAnalysedPart{}), newDicomPart("m", "b", "b", nil, dicomAnalysedPart{}), newDicomPart("m", "c", "c", empty, dicomAnalysedPart{})}, nil
	}
	// The estimate was too low, and there is memory for all voxels.
	need = func(*dicomAnalysisInput) int64 { return 30 << 20 }
	if result, _, err := measureTrunk(t, s, fake); err != nil || result.ReducedResolution != nil || len(tried) != 2 || allowed[1] != 30<<20 {
		t.Errorf("%v: tried %v with %v", err, tried, allowed)
	}
	// Slices are averaged last, and a refusal for their thickness is passed over.
	tried = nil
	need = func(in *dicomAnalysisInput) int64 { return map[int]int64{0: 900 << 20, 1: 800 << 20}[in.reduce.Slices] }
	result, masks, err := measureTrunk(t, s, fake)
	if err != nil || len(tried) != 4 || tried[1] != [2]int{2, 1} || tried[2] != [2]int{3, 1} || tried[3] != [2]int{3, 2} {
		t.Fatalf("%v: tried %v", err, tried)
	}
	if r := result.ReducedResolution; r.FactorSlices != 2 || r.VoxelMm != (segment.VoxelMm{Slice: 6, Row: 6, Column: 6}) || r.Limit.NeededBytes < 900<<20 {
		t.Errorf("%+v", r)
	}
	if box, _ := masks[0].mask.Bounds(); len(masks) != 1 || box != (segment.Box{Slices: segment.Range{Start: 2, End: 4}, Rows: segment.Range{Start: 6, End: 9}, Columns: segment.Range{Start: 9, End: 12}}) {
		t.Errorf("%d masks, the first in %v", len(masks), box)
	}
	other = func(in *dicomAnalysisInput) error {
		if in.volume.SliceThicknessMm > 3 {
			return &spine.Refusal{Reason: spine.ReasonThickSlices}
		}
		return nil
	}
	if _, _, err := measureTrunk(t, s, fake); err == nil || !strings.Contains(err.Error(), "even at reduced resolution") {
		t.Errorf("thick slices after averaging: %v", err)
	}
	// Any other refusal is that of the series.
	need = func(in *dicomAnalysisInput) int64 { return map[int]int64{0: 900 << 20}[in.reduce.InPlane] }
	other = func(*dicomAnalysisInput) error { return &aorta.Refusal{Reason: aorta.ReasonNotInView, Message: "none"} }
	if _, _, err := measureTrunk(t, s, fake); err == nil || err.Error() != "none" {
		t.Error(err)
	}
}

func TestDicomEnlargeNeedsMemory(t *testing.T) {
	s := trunkServer(t)
	in := &dicomAnalysisInput{s: s, series: &dicomSeries{manifest: &volume.Manifest{Rows: 512, Cols: 512, Slices: make([]volume.Slice, 60000)}}}
	mask, _ := segment.NewMask(segment.Dims{Slices: 20000, Rows: 256, Columns: 256})
	mask.Add(0, segment.Run{End: 1})
	mask.Add(19999, segment.Run{End: 1})
	if _, err := in.enlarge(t.Context(), &dicomMemory{}, []*dicomNewMask{{mask: mask}}, &segment.Reduction{FactorSlices: 3, FactorInPlane: 2}); !errors.Is(err, errDicomPartsTooLarge) {
		t.Error(err)
	}
}

func TestDicomRestoreMovesSharedPartsOnce(t *testing.T) {
	type part struct {
		Slice  int
		Points []segment.Point
		Hidden *segment.Point `json:"-"`
		Name   string
		within segment.Point
	}
	points, hidden, theirs := []segment.Point{{Slice: 1, Row: 1, Column: 1}}, segment.Point{Row: 7}, []spine.Box{{Rows: spine.Range{Start: 1, End: 2}}}
	result := struct {
		First, Second part
		None          *part
		Of            []spine.Box
	}{part{4, points, &hidden, "a", segment.Point{Row: 7}}, part{Points: points}, nil, theirs}
	in := &dicomAnalysisInput{reduce: segment.Reduce{Slices: 1, InPlane: 2}, kept: []any{theirs}}
	in.restore(&result)
	if points[0] != (segment.Point{Slice: 1, Row: 2.5, Column: 2.5}) || result.First.Slice != 4 || hidden.Row != 7 || result.First.within.Row != 7 || theirs[0].Rows.End != 2 {
		t.Errorf("%+v %+v %+v", result, points, hidden)
	}
}

func TestDicomMemoryOfAnAnalysis(t *testing.T) {
	if got := (dicomConfig{}).analysisBytes(); got != dicomDefaultMaxBytes {
		t.Errorf("without a setting: %d", got)
	}
	memory, most := dicomMaskMemory, dicomMaskMemoryMost
	defer func() { dicomMaskMemory, dicomMaskMemoryMost = memory, most }()
	c := dicomConfig{MaxAnalysisBytes: 3 << 30}
	if got := c.analysisBytes(); got != dicomMaskMemoryBytes {
		t.Errorf("beyond the shared memory: %d", got)
	}
	growDicomMemory(1 << 20) // less changes nothing
	if dicomMaskMemory != memory {
		t.Error("the shared memory shrank")
	}
	growDicomMemory(c.MaxAnalysisBytes)
	if c.analysisBytes() != 3<<30 || !dicomMaskMemory.TryAcquire(3<<30) {
		t.Error("the shared memory did not grow")
	}
}

func TestDicomReductions(t *testing.T) {
	for mm, want := range map[segment.Spacing]int{{Slice: 0.6, Row: 0.8, Column: 0.8}: 5, {Slice: 3, Row: 0.98, Column: 0.98}: 1, {Slice: 3, Row: 2, Column: 2}: 0} {
		if got := dicomReductions(mm); len(got) != want {
			t.Errorf("%v: %v", mm, got)
		}
	}
}

func TestDicomBowelAtReducedResolution(t *testing.T) {
	s := bellyServer(t)
	coarseAllowed(t)
	q := `"key":"` + bellyBefore + `"`
	whole := anaAsk[dicomBowelAnswer](t, s, "bowel", q).Bowel
	dicomAnalyses.forget("")
	deleteTestAnalyses(t, s, bellyBefore)
	s.Dicom.MaxAnalysisBytes = 100 << 20
	small := anaAsk[dicomBowelAnswer](t, s, "bowel", q).Bowel
	if small.ReducedResolution == nil || len(small.Segments) != len(whole.Segments) || !near(small.Contents.GasMl.Value, whole.Contents.GasMl.Value, whole.Contents.GasMl.Value/7) {
		t.Fatalf("%+v: %v ml of gas, in all voxels %v", small.ReducedResolution, small.Contents.GasMl.Value, whole.Contents.GasMl.Value)
	}
	if a, b := whole.Segments[0].Box, small.Segments[0].Box; !near(float64(a.Columns.End), float64(b.Columns.End), 3) || !near(float64(a.Slices.Start), float64(b.Slices.Start), 2) {
		t.Errorf("%v, in all voxels %v", b, a)
	}
}

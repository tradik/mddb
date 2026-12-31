package spine

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"mddb/internal/segment"
)

// coarse voxels are enough where nothing is measured.
var coarse = segment.Spacing{Slice: 1.5, Row: 1.5, Column: 1.5}

func TestRefusedBeforeReading(t *testing.T) {
	good := Series{
		Dims: segment.Dims{Slices: 100, Rows: 100, Columns: 100}, Spacing: millimetre, Modality: "CT",
		RowDirection: supine[0], ColumnDirection: supine[1], SliceDirection: supine[2],
	}
	for name, c := range map[string]struct {
		change func(*Series)
		reason string
	}{
		"not a CT":          {func(s *Series) { s.Modality = "MR" }, ReasonNotCT},
		"few slices":        {func(s *Series) { s.Dims.Slices = 5 }, ReasonGeometry},
		"too many":          {func(s *Series) { s.Dims.Rows = segment.MaxDimension + 1 }, ReasonGeometry},
		"no spacing":        {func(s *Series) { s.Spacing.Row = 0 }, ReasonGeometry},
		"one plane":         {func(s *Series) { s.ColumnDirection = s.RowDirection }, ReasonGeometry},
		"far slices":        {func(s *Series) { s.Spacing.Slice = 5 }, ReasonThickSlices},
		"thick slices":      {func(s *Series) { s.SliceThicknessMm = 5 }, ReasonThickSlices},
		"rows far apart":    {func(s *Series) { s.ColumnDirection, s.SliceDirection, s.Spacing.Row = supine[2], supine[1], 4 }, ReasonThickSlices},
		"directions missed": {func(s *Series) { s.SliceDirection = Vec{} }, ReasonGeometry},
	} {
		t.Run(name, func(t *testing.T) {
			s := good
			c.change(&s)
			refused(t, s, c.reason)
		})
	}
}

func TestRefusedScans(t *testing.T) {
	wholeScan(t)
	empty := func(at Vec) float64 {
		if at[0]*at[0]/98/98+(at[1]-10)*(at[1]-10)/78/78 > 1 {
			return -1000
		}
		return 50
	}
	refused(t, drawn(empty, 12, Vec{-100, -70, 0}, Vec{100, 90, 200}, supine, coarse), ReasonNoSpine)
	few := &phantom{blocks: lumbar().blocks[5:], noise: 12, soft: 50}
	refused(t, few.scan(supine, coarse), ReasonTooFewVertebrae)

	for i := range few.blocks {
		few.blocks[i].implants = true
	}
	refused(t, few.scan(supine, coarse), ReasonMetal)
	fixed := lumbar()
	for i := range fixed.blocks {
		fixed.blocks[i].implants = i > 2
	}
	refused(t, fixed.scan(supine, millimetre), ReasonMetal)

	s := lumbar().scan(supine, coarse)
	_, err := Analyse(t.Context(), s, Options{MaxBytes: 1 << 20})
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Reason != ReasonTooLarge {
		t.Errorf("got %v", err)
	}
	if bytes := Bytes(s); bytes < workBytes+2*int64(s.Dims.Slices*s.Dims.Rows*s.Dims.Columns) {
		t.Errorf("Bytes is %d", bytes)
	}
}

func TestMetalAtOneLevel(t *testing.T) {
	wholeScan(t)
	p := lumbar()
	p.find("L3").implants = true
	s := analysed(t, p, supine, millimetre)
	if v := vertebraOf(t, s, "L3"); !v.Metal || v.HeightRatio != 0 || v.Confidence > 0.5 {
		t.Errorf("metal %v, ratio %v, confidence %v", v.Metal, v.HeightRatio, v.Confidence)
	}
	if v := vertebraOf(t, s, "L1"); v.Metal {
		t.Error("L1 counts as beside metal")
	}
	if len(s.Warnings) != 1 {
		t.Errorf("warnings %v", s.Warnings)
	}
	for mark := range marks(s) {
		if strings.HasPrefix(mark, "L3 ") {
			t.Errorf("%s is marked beside metal", mark)
		}
	}
}

func TestOptions(t *testing.T) {
	for name, o := range map[string]Options{
		"ratio above 1":     {MinDiscHeightRatio: 1.5},
		"negative":          {MaxOffsetMm: -1},
		"slices":            {MaxSliceMm: 5},
		"memory":            {MaxBytes: -1},
		"too many curves":   {Curves: make([]LevelRange, MaxCurves+1)},
		"curve upside down": {Curves: []LevelRange{{From: 3, To: 2}}},
	} {
		if _, err := Analyse(t.Context(), Series{}, o); !errors.Is(err, ErrOptions) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestOwnThresholds(t *testing.T) {
	wholeScan(t)
	s, err := Analyse(t.Context(), lumbar().scan(supine, millimetre), Options{
		MinDiscHeightRatio: 1, MaxOffsetMm: 0.01, Curves: []LevelRange{{From: 2, To: 4}, {From: 2, To: 40}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.LevelsToReview) == 0 || s.Options.MinCanalRatio != DefaultMinCanalRatio {
		t.Errorf("%d marked with options %+v", len(s.LevelsToReview), s.Options)
	}
	last := s.Curvatures[len(s.Curvatures)-1]
	if last.Kind != CurveRequested || last.From != "T12" || last.To != "L2" {
		t.Errorf("requested curve %+v", last)
	}
}

func TestReadError(t *testing.T) {
	wholeScan(t)
	s := lumbar().scan(supine, coarse)
	padding := int16(-1000)
	s.Padding = &padding
	s.Reader.(*memory).failAt = 20
	if _, err := Analyse(t.Context(), s, Options{}); !errors.Is(err, errRead) {
		t.Errorf("got %v", err)
	}
}

// probe is a context that ends at the limit-th question whether it did, and
// notes from where each question came first.
type probe struct {
	context.Context
	mu    sync.Mutex
	asked int
	limit int
	first map[string]int
}

func (p *probe) Err() error {
	var pcs [12]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs[:])])
	var from strings.Builder
	for {
		frame, more := frames.Next()
		if strings.Contains(frame.Function, "spine") {
			fmt.Fprint(&from, frame.Function, frame.Line, " ")
		}
		if !more {
			break
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked++
	if p.first != nil {
		if _, ok := p.first[from.String()]; !ok {
			p.first[from.String()] = p.asked
		}
	}
	if p.limit > 0 && p.asked >= p.limit {
		return context.Canceled
	}
	return nil
}

// A cancellation ends the work wherever it is.
func TestCancelled(t *testing.T) {
	wholeScan(t)
	s := lumbar().scan(supine, coarse)
	calls := &probe{Context: t.Context(), first: map[string]int{}}
	if _, err := Analyse(calls, s, Options{}); err != nil {
		t.Fatal(err)
	}
	var limits []int
	for _, at := range calls.first {
		limits = append(limits, at)
	}
	slices.Sort(limits)
	// The parts of the work that run in parallel ask from the same place, so the
	// last questions are tried as well.
	for at := calls.asked; at > calls.asked-60; at -= 6 {
		limits = append(limits, at)
	}
	for at := limits[0]; at < calls.asked; at += 50 {
		limits = append(limits, at)
	}
	for _, limit := range limits {
		t.Run(fmt.Sprint("after ", limit), func(t *testing.T) {
			if _, err := Analyse(&probe{Context: t.Context(), limit: limit}, s, Options{}); !errors.Is(err, context.Canceled) {
				t.Errorf("got %v", err)
			}
		})
	}
}

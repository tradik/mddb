package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	json "mddb/internal/jsonx"
	"mddb/internal/segment"

	"golang.org/x/sync/semaphore"
)

const segRequest = `{"collection":"docs","key":"` + serKey + `",` + mskBox + `}`

// segHurry makes requests wait only briefly for a place or for memory.
func segHurry(t *testing.T) {
	t.Helper()
	wait := dicomSegmentWait
	dicomSegmentWait = 20 * time.Millisecond
	t.Cleanup(func() { dicomSegmentWait = wait })
}

// segFill uses up a limit until the returned function is called.
func segFill(t *testing.T, limit *semaphore.Weighted, all int64) func() {
	t.Helper()
	if !limit.TryAcquire(all) {
		t.Fatal("an earlier request did not give back what it took")
	}
	return func() { limit.Release(all) }
}

// segNarrow is a CT with one column, which takes 64 bits of a mask per voxel.
func segNarrow(rows, slices int) *serSeries {
	c := serCT()
	c.header.Rows, c.header.Cols, c.header.PaddingValue = rows, 1, nil
	positions := make([]float64, slices)
	for i := range positions {
		positions[i] = float64(i)
	}
	c.place(positions...)
	c.value = func(int, int, int) uint16 { return 1024 }
	return c
}

// R-01: regions have places of their own. Taking all of them leaves searches
// alone, and the other way round.
func TestDicomSegmentPlaces(t *testing.T) {
	segHurry(t)
	t.Setenv("MDDB_SEARCH_MAX_CONCURRENT", "1")
	t.Setenv("MDDB_SEARCH_QUEUE_TIMEOUT_MS", "20")
	s := serServer(t)
	s.SearchLimiter = newSearchLimiter()
	measure := func() int {
		return owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodPost, "/v1/dicom/measure", strings.NewReader(`{"collection":"docs","key":"`+serKey+`"}`),
			map[string]string{"Content-Type": "application/json"}).Code
	}

	free := segFill(t, dicomSegmentPlaces, dicomMaxSegments)
	rec := mskCall(t, s, "/v1/dicom/segment", "application/json", segRequest)
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "10" || !strings.Contains(rec.Body.String(), "try again later") {
		t.Errorf("no free place: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	args := map[string]any{}
	if err := json.Unmarshal([]byte(segRequest), &args); err != nil {
		t.Fatal(err)
	}
	res, _ := mcpCallAs(s, &JWTClaims{Username: "alice"}, "dicom_segment", args)["result"].(map[string]any)
	if got, _ := res["structuredContent"].(map[string]any); res["isError"] != true || got["status"] != http.StatusServiceUnavailable {
		t.Errorf("no free place for the tool: %v", res)
	}
	if status := measure(); status != http.StatusOK {
		t.Errorf("measuring while regions are grown: %d", status)
	}
	free()

	_, release, err := s.searchSlot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status := measure(); status != http.StatusServiceUnavailable {
		t.Errorf("measuring without a search slot: %d", status)
	}
	mskSegment(t, s, mskBox)
	release()
	segFill(t, dicomSegmentPlaces, dicomMaxSegments)()
}

// The limit a tenant has on its searches counts regions, and is given back.
func TestDicomSegmentTenantLimit(t *testing.T) {
	segHurry(t)
	s := limitServer(t)
	setLimits(t, s, "t1", TenantLimits{MaxConcurrentSearches: 1})
	ctx, req := context.WithValue(context.Background(), authContextKey, tina), &dicomSegmentRequest{}
	_, release, err := s.dicomSlot(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var limited *TenantLimitError
	if _, _, err := s.dicomSlot(ctx, req); !errors.As(err, &limited) {
		t.Errorf("a second region: %v", err)
	}
	release()
	free := segFill(t, dicomSegmentPlaces, dicomMaxSegments)
	if _, _, err := s.dicomSlot(ctx, req); !errors.Is(err, errDicomSegmentBusy) {
		t.Errorf("no free place: %v", err)
	}
	free()
	if n := s.tenantLimiter().inUse("s|t1"); n != 0 {
		t.Errorf("%d slots of the tenant leaked", n)
	}
}

// R-02: regions and mask imports share one amount of memory.
func TestDicomMaskMemoryIsShared(t *testing.T) {
	segHurry(t)
	s := serServer(t)
	form := mskForm("docs", serKey, `{"1":"a","2":"b"}`, mskHalves)
	free := segFill(t, dicomMaskMemory, dicomMaskMemoryBytes)
	for path, request := range map[string][2]string{"/v1/dicom/segment": {"application/json", segRequest}, "/v1/dicom/mask": {mskFormType, form}} {
		if rec := mskCall(t, s, path, request[0], request[1]); rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "10" {
			t.Errorf("%s without memory: %d %s", path, rec.Code, rec.Body)
		}
	}
	free()
	mskSegment(t, s, mskBox)
	if status, got, body := mskImport(t, s, form); status != http.StatusCreated || len(got.Masks) != 2 {
		t.Errorf("%d %s", status, body)
	}
	segFill(t, dicomMaskMemory, dicomMaskMemoryBytes)()

	memory := &dicomMemory{}
	for _, c := range []struct {
		bytes, held int64
		want        error
	}{{100, 100, nil}, {50, 100, nil}, {200, 200, nil}, {dicomMaskMemoryBytes + 1, 0, errDicomSegmentTooLarge}} {
		if err := memory.reserve(t.Context(), c.bytes, errDicomSegmentTooLarge); !errors.Is(err, c.want) || memory.held != c.held {
			t.Errorf("%d bytes: %v, %d held", c.bytes, err, memory.held)
		}
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if err := memory.reserve(gone, 100, errDicomSegmentTooLarge); !errors.Is(err, context.Canceled) || memory.held != 0 {
		t.Errorf("a client that left: %v", err)
	}
}

// R-01: a region that takes too long is given up, and says what to do.
func TestDicomSegmentDeadline(t *testing.T) {
	s := serServer(t)
	deadline := dicomSegmentDeadline
	t.Cleanup(func() { dicomSegmentDeadline = deadline })
	dicomSegmentDeadline = time.Nanosecond
	rec := mskCall(t, s, "/v1/dicom/segment", "application/json", segRequest)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "took too long") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if masks, err := s.dicomMasksOf("docs", serKey); err != nil || len(masks) != 0 {
		t.Errorf("stored all the same: %v %v", masks, err)
	}
	dicomSegmentDeadline = deadline
	// The end of the client's own time is not that of the server's.
	ctx, cancel := context.WithTimeout(t.Context(), time.Nanosecond)
	defer cancel()
	req := &dicomSegmentRequest{Collection: "docs", Key: serKey, Tolerance: new(5), Seeds: []dicomSeed{{2, 5, 6}}}
	if _, err := s.dicomSegment(ctx, req); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the client's deadline: %v", err)
	}
}

// Batches are sized by the words of a mask, not by its voxels.
func TestDicomMaskBatchSize(t *testing.T) {
	for _, c := range []struct {
		dims         segment.Dims
		masks, batch int
	}{
		{segment.Dims{Slices: 600, Rows: 512, Columns: 512}, 104, 13},
		{segment.Dims{Slices: 2000, Rows: 512, Columns: 512}, 104, 4},
		{segment.Dims{Slices: 150, Rows: 16384, Columns: 1}, 31, 13},
		{segment.Dims{Slices: 1, Rows: 1, Columns: 16384}, 255, 131072},
		{segment.Dims{Slices: 4000, Rows: 16384, Columns: 1}, 31, 0}, // one is too large
		{segment.Dims{Slices: 1600, Rows: 16384, Columns: 1}, 255, 0},
	} {
		batch, err := dicomMaskBatch(c.dims, c.masks)
		if batch != c.batch || (batch == 0) != errors.Is(err, errDicomMasksTooLarge) {
			t.Errorf("%v, %d masks: %d at once, %v", c.dims, c.masks, batch, err)
		}
	}
}

// segPeak returns how much the heap grew at most while fn ran.
func segPeak(fn func()) int64 {
	defer debug.SetGCPercent(debug.SetGCPercent(10)) // little garbage: the peak is what is in use
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	before, peak := stats.HeapAlloc, stats.HeapAlloc
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			runtime.ReadMemStats(&stats)
			peak = max(peak, stats.HeapAlloc)
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
	fn()
	close(stop)
	<-done
	return int64(peak - before) // #nosec G115 -- peak starts at before
}

// R-02: 31 labels in a series one column wide took 600 MB, all at once.
func TestDicomMaskImportNarrowSeries(t *testing.T) {
	const rows, slices, labels = 16384, 150, 31
	s := dicomTestServer(t)
	segNarrow(rows, slices).store(t, s, "docs", serKey)
	names, volume := map[string]string{}, make([]byte, rows*slices)
	for i := range labels {
		names[fmt.Sprint(i+1)] = fmt.Sprintf("part %d", i+1)
	}
	for i := range volume {
		volume[i] = byte(i%labels + 1)
	}
	list, err := json.Marshal(names)
	if err != nil {
		t.Fatal(err)
	}
	form := mskForm("docs", serKey, string(list), string(volume))
	peak := segPeak(func() {
		if status, got, body := mskImport(t, s, form); status != http.StatusCreated || len(got.Masks) != labels {
			t.Errorf("%d %.300s", status, body)
		}
	})
	if peak > 450<<20 {
		t.Errorf("the heap grew by %d MB", peak>>20)
	}
}

// What takes too much is refused before the memory is taken.
func TestDicomNarrowSeriesTooLarge(t *testing.T) {
	s := dicomTestServer(t)
	segNarrow(segment.MaxDimension, 520).store(t, s, "docs", serKey)
	const fields = `{"collection":"docs","key":"` + serKey + `","label":"x","seeds":[{"slice":5,"row":100,"column":0}],"huMin":-5,"huMax":5`
	for _, c := range []struct{ name, path, contentType, body, want string }{
		{"region", "/v1/dicom/segment", "application/json", fields + `,"openingRadius":1}`, "too large to grow a region"},
		{"region in some slices", "/v1/dicom/segment", "application/json", fields + `,"slices":{"start":4,"end":7}}`, "not bounded"},
		{"mask", "/v1/dicom/mask", mskFormType, mskForm("docs", serKey, `{"1":"a"}`, "x"), "too much memory"},
	} {
		peak := segPeak(func() {
			if rec := mskCall(t, s, c.path, c.contentType, c.body); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), c.want) {
				t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
			}
		})
		if peak > 64<<20 {
			t.Errorf("%s: the heap grew by %d MB", c.name, peak>>20)
		}
	}
	if err := dicomGrowError(segment.ErrTooLarge, segment.Report{}); !errors.Is(err, errDicomSegmentTooLarge) {
		t.Errorf("the limit of the package: %v", err)
	}
	// An import can make the series larger between the arrival of a form and
	// its turn.
	d, err := s.openDicomSeries(t.Context(), "docs", serKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := (&dicomMemory{}).reserve(t.Context(), d.splitBytes(4), errDicomMasksTooLarge); !errors.Is(err, errDicomMasksTooLarge) {
		t.Errorf("four masks: %v", err)
	}
	err = s.importMaskBatch(t.Context(), &dicomMaskImport{Collection: "docs", Key: serKey}, make([]dicomMaskLabelOf, 4), &dicomMemory{}, nil)
	if !errors.Is(err, errDicomMasksTooLarge) {
		t.Errorf("a batch of four: %v", err)
	}
}

// A client that leaves while it waits is not told that the server is busy.
func TestDicomShareOfAClientThatLeft(t *testing.T) {
	limit := semaphore.NewWeighted(1)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := takeDicomShare(gone, limit, 2); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

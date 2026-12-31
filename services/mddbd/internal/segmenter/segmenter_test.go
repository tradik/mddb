package segmenter_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"mddb/internal/httpclient"
	"mddb/internal/segmenter"
	"mddb/internal/segmenter/fakeservice"
)

// slab is a series whose values are the number of the voxel.
type slab struct {
	grid segmenter.Grid
	fail error
}

func (s slab) ReadSlice(_ context.Context, index int, dst []int16) error {
	for i := range dst {
		dst[i] = int16((index*len(dst) + i) & 0x7fff)
	}
	return s.fail
}

func volume() *segmenter.Volume {
	g := segmenter.Grid{Slices: 2, Rows: 3, Columns: 4, OriginMm: [3]float64{1, 2, 3},
		ColumnStepMm: [3]float64{0.5, 0, 0}, RowStepMm: [3]float64{0, 0.5, 0}, SliceStepMm: [3]float64{0, 0, 2}}
	return &segmenter.Volume{Grid: g, Reader: slab{grid: g}, Padding: new(int16(5))}
}

func start(t *testing.T) (*fakeservice.Service, *segmenter.Client) {
	t.Helper()
	s := fakeservice.New()
	t.Cleanup(s.Close)
	s.Token = "word"
	s.Table = []segmenter.Structure{{Label: 1, Name: "low", Confidence: new(0.75)}, {Label: 200, Name: "high"}, {Label: 9, Name: "nothing"}}
	s.Label = func(_, _, _ int, hu int16) uint8 {
		switch {
		case hu >= 20:
			return 200
		case hu >= 0 && hu < 4:
			return 1
		}
		return 0
	}
	c, err := segmenter.New(segmenter.Config{Poll: time.Millisecond, URL: s.URL + "/", Token: "word"})
	if err != nil {
		t.Fatal(err)
	}
	return s, c
}

func withVectors(s *fakeservice.Service) {
	s.Dimension = 2
	s.Table[1].Vector = []float32{1, -2}
	s.Patches = &segmenter.Patches{OriginMm: [3]float64{1, 2, 3}, StepMm: 8, SizeMm: 16, Dimensions: [3]int{2, 1, 3},
		List: []segmenter.Patch{{At: [3]int{0, 0, 0}, Vector: []float32{3, 4}}, {At: [3]int{1, 0, 2}, Vector: []float32{5, 6}}}}
}

func TestSegment(t *testing.T) {
	s, c := start(t)
	withVectors(s)
	info, err := c.Info(t.Context())
	if err != nil || info.Model != s.Model || !info.Ready || len(info.Structures) != 3 || info.EmbeddingDimension != 2 {
		t.Fatalf("%+v %v", info, err)
	}
	res, err := c.Segment(t.Context(), volume(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Model != s.Model || res.Dimension != 2 || len(res.Structures) != 3 {
		t.Fatalf("%+v", res)
	}
	low, high, none := res.Structures[0], res.Structures[1], res.Structures[2]
	if low.Voxels != 4 || *low.Confidence != 0.75 || low.Vector != nil || high.Voxels != 4 || !slices.Equal(high.Vector, []float32{1, -2}) || none.Voxels != 0 {
		t.Errorf("%+v", res.Structures)
	}
	if p := res.Patches; p.StepMm != 8 || p.SizeMm != 16 || len(p.List) != 2 || p.List[1].At != [3]int{1, 0, 2} || !slices.Equal(p.List[1].Vector, []float32{5, 6}) {
		t.Errorf("%+v", res.Patches)
	}
	masks, err := res.Split([]uint8{1, 200})
	if err != nil || masks[1].Count() != 4 || masks[200].Count() != 4 {
		t.Fatalf("%v %v", masks, err)
	}
	if b, _ := masks[200].Bounds(); b.Slices.Start != 1 {
		t.Errorf("%+v", b)
	}
	// What was sent: the contract, the geometry and the values, and nothing else.
	got := s.Received()[0]
	id := got.Line[strings.Index(got.Line, `"jobId":"`)+9:][:32]
	want := `{"contractVersion":1,"jobId":"` + id + `","unit":"HU","dataType":"int16","grid":{"slices":2,"rows":3,"columns":4,"originMm":[1,2,3],` +
		`"columnStepMm":[0.5,0,0],"rowStepMm":[0,0.5,0],"sliceStepMm":[0,0,2]}}` + "\n"
	if got.Line != want {
		t.Errorf("sent %s", got.Line)
	}
	if got.Values[5] != segmenter.Outside || got.Values[23] != 23 {
		t.Errorf("%v", got.Values)
	}
	if calls := s.Calls(); !slices.Equal(calls, []string{"GET info", "POST job", "GET job", "GET result", "DELETE job"}) || s.Jobs() != 0 {
		t.Errorf("%v, %d jobs kept", calls, s.Jobs())
	}
	if again, err := c.Segment(t.Context(), volume(), nil); err != nil || again == nil || strings.Contains(s.Received()[1].Line, id) {
		t.Errorf("a second job with the same number: %v", err)
	}
}

func TestSegmentReportsProgress(t *testing.T) {
	s, c := start(t)
	s.Hold = make(chan struct{})
	seen := 0
	_, err := c.Segment(t.Context(), volume(), func(p segmenter.Progress) {
		if seen++; p.State != segmenter.StateRunning || *p.Fraction != 0.5 {
			t.Errorf("%+v", p)
		}
		if seen == 3 {
			close(s.Hold)
		}
	})
	if err != nil || seen != 3 {
		t.Fatalf("%d %v", seen, err)
	}
	s.State = `{"state":"queued","progress":7}`
	ctx, cancel := context.WithCancel(t.Context())
	_, err = c.Segment(ctx, volume(), func(p segmenter.Progress) {
		if p.Fraction != nil {
			t.Errorf("a part of %g", *p.Fraction)
		}
		cancel()
	})
	if !errors.Is(err, context.Canceled) || s.Jobs() != 0 {
		t.Errorf("%v, %d jobs kept after a cancellation", err, s.Jobs())
	}
}

func TestSegmentFailures(t *testing.T) {
	status := func(kind string, code int) func(*fakeservice.Service) {
		return func(s *fakeservice.Service) { s.Status[kind] = code }
	}
	state := func(text string) func(*fakeservice.Service) {
		return func(s *fakeservice.Service) { s.State = text }
	}
	for name, c := range map[string]struct {
		change func(*fakeservice.Service)
		want   error
		text   string
	}{
		"busy":          {status("POST job", http.StatusServiceUnavailable), segmenter.ErrBusy, ""},
		"many":          {status("POST job", http.StatusTooManyRequests), segmenter.ErrBusy, ""},
		"refused":       {status("POST job", http.StatusBadRequest), nil, "status 400"},
		"redirect":      {status("POST job", http.StatusTemporaryRedirect), nil, "status 307"},
		"token":         {func(s *fakeservice.Service) { s.Token = "other" }, nil, "status 401"},
		"lost":          {status("GET job", http.StatusNotFound), segmenter.ErrLost, ""},
		"polls fail":    {status("GET job", http.StatusBadGateway), nil, "status 502"},
		"failed":        {state(`{"state":"failed"}`), segmenter.ErrFailed, ""},
		"unknown state": {state(`{"state":"resting"}`), nil, "unknown state"},
		"no JSON":       {state(`{`), nil, "no JSON"},
		"no result":     {status("GET result", http.StatusInternalServerError), nil, "status 500"},
	} {
		s, client := start(t)
		c.change(s)
		_, err := client.Segment(t.Context(), volume(), nil)
		if err == nil || c.want != nil && !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.text) || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: %v", name, err)
		}
		if calls := s.Calls(); calls[len(calls)-1] != "DELETE job" {
			t.Errorf("%s: the job was not deleted: %v", name, calls)
		}
	}
	s, client := start(t)
	v := volume()
	broken := errors.New("the slice cannot be read")
	v.Reader = slab{v.Grid, broken}
	if _, err := client.Segment(t.Context(), v, nil); !errors.Is(err, broken) || len(s.Received()) != 0 {
		t.Errorf("%v", err)
	}
}

func TestSegmentRefusesInvalidResults(t *testing.T) {
	line := func(name string, value any) func(*fakeservice.Service) {
		return func(s *fakeservice.Service) { s.Line = func(l map[string]any) { l[name] = value } }
	}
	table := func(rows ...segmenter.Structure) func(*fakeservice.Service) {
		return line("structures", rows)
	}
	embedding := func(change func(e map[string]any)) func(*fakeservice.Service) {
		return func(s *fakeservice.Service) {
			withVectors(s)
			s.Line = func(l map[string]any) { change(l["embeddings"].(map[string]any)) }
		}
	}
	patches := func(name string, value any) func(*fakeservice.Service) {
		return embedding(func(e map[string]any) { e["patches"].(map[string]any)[name] = value })
	}
	numbers := func(change func([]byte) []byte) func(*fakeservice.Service) {
		return func(s *fakeservice.Service) { withVectors(s); s.Numbers = change }
	}
	packed := func(change func([]byte) []byte) func(*fakeservice.Service) {
		return func(s *fakeservice.Service) { s.Packed = change }
	}
	grid := volume().Grid
	grid.Rows++
	moved := volume().Grid
	moved.SliceStepMm[2] = 2.5
	const labels = 24
	for name, c := range map[string]struct {
		change func(*fakeservice.Service)
		text   string
	}{
		"version":          {line("contractVersion", 2), "another version"},
		"job":              {line("jobId", "x"), "another job"},
		"model":            {line("model", map[string]string{"id": "x"}), "name its model"},
		"rows":             {line("grid", grid), "grid is not that"},
		"spacing":          {line("grid", moved), "grid is not that"},
		"label 0":          {table(segmenter.Structure{Name: "x"}), "different numbers"},
		"label twice":      {table(segmenter.Structure{Label: 1, Name: "x"}, segmenter.Structure{Label: 1, Name: "y"}), "different numbers"},
		"label 256":        {line("structures", []map[string]any{{"label": 256, "name": "x"}}), "no JSON"},
		"name":             {table(segmenter.Structure{Label: 1, Name: "x\ny"}), "one line"},
		"confidence":       {table(segmenter.Structure{Label: 1, Name: "x", Confidence: new(1.5)}), "confidence"},
		"unknown label":    {table(segmenter.Structure{Label: 1, Name: "x"}), "not in the table"},
		"dimension":        {embedding(func(e map[string]any) { e["dimension"] = 0 }), "length of a vector"},
		"long vectors":     {embedding(func(e map[string]any) { e["dimension"] = segmenter.MaxDimension + 1 }), "length of a vector"},
		"vector of nobody": {embedding(func(e map[string]any) { e["structures"] = []int{77} }), "no label"},
		"places":           {patches("dimensions", [3]int{0, 1, 1}), "places along"},
		"more than places": {patches("dimensions", [3]int{1, 1, 1}), "no more than places"},
		"no patches":       {patches("count", 0), "no more than places"},
		"step":             {patches("stepMm", 0), "step and the size"},
		"size":             {patches("sizeMm", 1e9), "step and the size"},
		"too many vectors": {embedding(func(e map[string]any) {
			e["dimension"] = 2048
			p := e["patches"].(map[string]any)
			p["count"] = 65536
			p["dimensions"] = [3]int{64, 64, 64}
		}), "more than 64 MiB"},
		"patch outside":     {numbers(func(b []byte) []byte { b[labels+8] = 9; return b }), "outside its grid"},
		"patch twice":       {numbers(func(b []byte) []byte { copy(b[labels+8+14:], []byte{0, 0, 0, 0, 0, 0}); return b }), "outside its grid"},
		"not finite":        {numbers(func(b []byte) []byte { copy(b[labels:], []byte{0, 0, 0x80, 0x7f}); return b }), "not finite"},
		"not finite, patch": {numbers(func(b []byte) []byte { copy(b[labels+14:], []byte{0, 0, 0x80, 0x7f}); return b }), "not finite"},
		"no labels":         {numbers(func([]byte) []byte { return nil }), "too early"},
		"no vectors":        {numbers(func(b []byte) []byte { return b[:labels] }), "too early"},
		"no patches follow": {numbers(func(b []byte) []byte { return b[:labels+8] }), "too early"},
		"half a patch":      {numbers(func(b []byte) []byte { return b[:labels+8+7] }), "too early"},
		"more numbers":      {numbers(func(b []byte) []byte { return append(b, 0) }), "more than its first line"},
		"not gzip":          {packed(func([]byte) []byte { return []byte("words") }), "unpacked"},
		"cut":               {packed(func(b []byte) []byte { return b[:12] }), "unpacked"},
		"damaged":           {packed(func(b []byte) []byte { b[len(b)-9] ^= 0xff; b[len(b)-12] ^= 0xff; b[len(b)-15] ^= 0xff; return b }), "the answer of the segmenter"},
		"wrong checksum": {func(s *fakeservice.Service) {
			s.Numbers = func(b []byte) []byte { return b[:10] }
			s.Packed = func(b []byte) []byte { b[len(b)-6] ^= 0xff; return b }
		}, "unpacked"},
		"endless first line": {packed(func([]byte) []byte { return zipped(bytes.Repeat([]byte(" "), 2<<20)) }), "longer than"},
		"no line":            {packed(func([]byte) []byte { return zipped([]byte("words\n")) }), "no JSON"},
		"huge":               {packed(func([]byte) []byte { return make([]byte, segmenter.MaxResultBytes+1) }), "larger than"},
	} {
		s, client := start(t)
		c.change(s)
		_, err := client.Segment(t.Context(), volume(), nil)
		var refused *segmenter.InvalidError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), c.text) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func zipped(data []byte) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write(data)
	_ = z.Close()
	return b.Bytes()
}

func TestInfoRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		value any
		text  string
	}{
		"contractVersion":    {9, "another version"},
		"model":              {map[string]string{}, "name its model"},
		"structures":         {[]string{" x"}, "one line"},
		"embeddingDimension": {-1, "length of a vector"},
	} {
		s, client := start(t)
		s.Info = map[string]any{name: c.value}
		if _, err := client.Info(t.Context()); err == nil || !strings.Contains(err.Error(), c.text) {
			t.Errorf("%s: %v", name, err)
		}
	}
	s, client := start(t)
	s.Info = map[string]any{"structures": slices.Repeat([]string{"x"}, 1025)}
	if _, err := client.Info(t.Context()); err == nil || !strings.Contains(err.Error(), "more than 1024") {
		t.Errorf("%v", err)
	}
	s.Close()
	if _, err := client.Info(t.Context()); err == nil || segmenter.TimedOut(err) {
		t.Errorf("a closed service: %v", err)
	}
}

func TestTimesOut(t *testing.T) {
	s := fakeservice.New()
	defer s.Close()
	s.Hold = make(chan struct{})
	c, err := segmenter.New(segmenter.Config{Poll: time.Millisecond, URL: s.URL, Timeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Segment(t.Context(), volume(), nil); !segmenter.TimedOut(err) || s.Jobs() != 0 {
		t.Errorf("%v", err)
	}
	if segmenter.TimedOut(segmenter.ErrBusy) {
		t.Error("no timeout was taken for one")
	}
}

// Pixels go to the configured address and to no other one it names. The label map
// of a service that marks nothing is a result too.
func TestSegmentFollowsNoRedirect(t *testing.T) {
	s := fakeservice.New()
	defer s.Close()
	srv := httptest.NewServer(http.RedirectHandler(s.URL+"/v1/info", http.StatusFound))
	defer srv.Close()
	c, err := segmenter.New(segmenter.Config{Poll: time.Millisecond, URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Info(t.Context()); err == nil || len(s.Calls()) != 0 {
		t.Errorf("%v, calls elsewhere: %v", err, s.Calls())
	}
	// A volume too large for one write to the network.
	if c, err = segmenter.New(segmenter.Config{Poll: time.Millisecond, URL: s.URL}); err != nil {
		t.Fatal(err)
	}
	v := volume()
	v.Grid.Rows, v.Grid.Columns = 700, 700
	if res, err := c.Segment(t.Context(), v, nil); err != nil || len(res.Structures) != 0 {
		t.Errorf("%+v %v", res, err)
	}
	s.Status["POST job"] = http.StatusBadRequest
	v.Grid.Slices = 200
	if _, err := c.Segment(t.Context(), v, nil); err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Errorf("a volume nobody read: %v", err)
	}
}

// A connection that breaks in the middle of an answer.
func TestBrokenAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusAccepted)
		case strings.HasSuffix(r.URL.Path, "/result") || strings.HasSuffix(r.URL.Path, "/info"):
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("x"))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"state":"done"}`))
		}
	}))
	defer srv.Close()
	c, err := segmenter.New(segmenter.Config{Poll: time.Millisecond, URL: srv.URL, Timeout: segmenter.MaxTimeout * 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Info(t.Context()); err == nil {
		t.Error("half an answer was taken")
	}
	// The service did not read the volume, which is no error of the series.
	if _, err := c.Segment(t.Context(), volume(), nil); err == nil || errors.Is(err, segmenter.ErrLost) {
		t.Errorf("%v", err)
	}
	if _, err := c.Segment(cancelled(t), volume(), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func cancelled(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func TestAddresses(t *testing.T) {
	for url, want := range map[string]bool{
		"https://models.example.org/seg": true, "http://127.0.0.1:9": true, "http://localhost:9": true,
		"http://models.example.org": false, "ftp://127.0.0.1": false, "models": false, "": false, "http://": false, "https://%": false,
		"https://user:word@models.example.org": false, "https://models.example.org?x=1": false, "https://models.example.org#x": false,
	} {
		if err := segmenter.CheckURL(url, false); (err == nil) != want {
			t.Errorf("%q: %v", url, err)
		}
	}
	if err := segmenter.CheckURL("http://models.example.org", true); err != nil {
		t.Error(err)
	}
	for _, url := range []string{"", "ftp://x", "http://10.1.2.3"} { // the last one is private
		if _, err := segmenter.New(segmenter.Config{URL: url, AllowHTTP: true}); !errors.Is(err, segmenter.ErrNotConfigured) {
			t.Errorf("%q: %v", url, err)
		}
	}
	c, err := segmenter.New(segmenter.Config{URL: "http://127.0.0.1:9/seg/"})
	if err != nil || c.Host() != "127.0.0.1:9" {
		t.Errorf("%v %v", c, err)
	}
	if httpclient.IsLoopbackHost("models.example.org") {
		t.Error("another machine is taken for this one")
	}
}

func TestSpacesAreApart(t *testing.T) {
	m := segmenter.Model{ID: "a", Version: "1"}
	if m.Space(2) == m.Space(3) || m.Space(2) == (segmenter.Model{ID: "a", Version: "2"}).Space(2) {
		t.Error("two models have one space")
	}
}

func TestSplitRefusesNoLabels(t *testing.T) {
	_, c := start(t)
	res, err := c.Segment(t.Context(), volume(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := res.Split(nil); err == nil {
		t.Error("no label was accepted")
	}
}

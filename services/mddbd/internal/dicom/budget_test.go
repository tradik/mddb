package dicom

import (
	"bytes"
	"errors"
	"io"
	"math"
	"math/rand/v2"
	"runtime"
	"testing"
)

// Images larger than one chunk read the same as small ones, whatever the size
// of a cell and wherever the rows and frames cross from chunk to chunk.
func TestPixelsAcrossChunks(t *testing.T) {
	const rows, columns, frames = 700, 701, 2 // 981 400 cells
	want := make([]int, rows*columns*frames)
	for i := range want {
		want[i] = i * 7 % 251
	}
	eight := make([]byte, len(want))
	for i, v := range want {
		eight[i] = byte(v) // #nosec G115 -- below 251
	}
	for _, c := range []struct {
		allocated int
		syntax    string
		pixels    []byte
	}{
		{8, uidExplicit, eight}, {12, uidExplicit, pack12(want...)}, {16, uidExplicit, words(explicitLE, want...)}, {16, uidBig, words(explicitBE, want...)},
	} {
		if len(c.pixels) <= chunkSize {
			t.Fatal("the image fits into one chunk")
		}
		p := picture{rows: rows, columns: columns, allocated: c.allocated, stored: c.allocated, photometric: "MONOCHROME2"}
		in := mustParse(t, p.fields(identified("CT").with(0x00280008, "IS", "2"), c.pixels).file(c.syntax), loadPixels)
		checkSlice(t, "the values", allValues(t, in), want...)
	}
}

// Loading an image costs its own size and no more, also when it is large.
func TestPixelsAreAllocatedOnce(t *testing.T) {
	const side = 2048
	p := picture{rows: side, columns: side, allocated: 16, stored: 16, photometric: "MONOCHROME2"}
	file := p.fields(identified("CT"), make([]byte, 2*side*side)).file(uidExplicit)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	in := mustParse(t, file, loadPixels)
	runtime.ReadMemStats(&after)
	check(t, "loaded", in.PixelError(), nil)
	if n := after.TotalAlloc - before.TotalAlloc; n > 2*side*side+(1<<20) {
		t.Errorf("%d bytes allocated for an image of %d", n, 2*side*side)
	}
}

// One image has a limit of its own, which frames do not share.
func TestFrameLimit(t *testing.T) {
	d := ctSlice(explicitLE)
	limits := Limits{MaxFramePixels: 12}
	check(t, "at the limit", mustParse(t, d.file(uidExplicit), Options{Pixels: LoadPixels, Limits: limits}).PixelError(), nil)
	limits.MaxFramePixels = 11
	in := mustParse(t, d.file(uidExplicit), Options{Pixels: StopBeforePixels, Limits: limits})
	check(t, "over the limit", errors.Is(in.PixelError(), ErrLimit), true)
	p := picture{rows: 3, columns: 4, allocated: 8, stored: 8, photometric: "MONOCHROME2"}
	frames := p.fields(identified("CT").with(0x00280008, "IS", "3"), make([]byte, 36))
	limits.MaxFramePixels = 12
	check(t, "three frames", mustParse(t, frames.file(uidExplicit), Options{Pixels: LoadPixels, Limits: limits}).PixelError(), nil)
}

// countingReader fails once more than left bytes were read through it.
type countingReader struct {
	io.Reader

	left *int
}

var errBudget = errors.New("budget spent")

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	if *c.left -= n; *c.left < 0 {
		return n, errBudget
	}
	return n, err
}

// What a deflated data set inflates to has a limit of its own and can be
// counted by the caller; other files are not affected by either.
func TestInflatedBudget(t *testing.T) {
	d := ctSlice(explicitLE).with(0x00091001, "OB", make([]byte, 100_000))
	limits := Limits{MaxInflatedBytes: 50_000}
	check(t, "over the limit", errors.Is(parseError(t, d.file(uidDeflated), Options{Limits: limits}), ErrLimit), true)
	mustParse(t, d.file(uidExplicit), Options{Limits: limits})
	limits.MaxInflatedBytes = 200_000
	mustParse(t, d.file(uidDeflated), Options{Limits: limits})

	left := 250_000
	opts := Options{WrapInflated: func(r io.Reader) io.Reader { return countingReader{r, &left} }}
	mustParse(t, d.file(uidExplicit), opts)
	check(t, "a plain file costs nothing", left, 250_000)
	mustParse(t, d.file(uidDeflated), opts)
	check(t, "counted", left < 150_000, true)
	mustParse(t, d.file(uidDeflated), opts)
	_, err := Parse(bytes.NewReader(d.file(uidDeflated)), opts)
	check(t, "spent", errors.Is(err, errBudget), true)
}

// Rounding never makes a summary contradict itself.
func TestSummaryOfLargeSimilarValues(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- the same numbers in every run
	for range 20_000 {
		s, err := NewSummarizer(SummaryOptions{}, Measure{})
		if err != nil {
			t.Fatal(err)
		}
		base := (r.Float64() - 0.5) * math.Pow(10, float64(r.IntN(35)))
		for range 1 + r.IntN(4) {
			base = math.Nextafter(base, math.Inf(r.IntN(3)-1))
			s.addValue(base, 1+r.Int64N(5))
		}
		if m := s.Summary(); !(m.Min <= m.Mean && m.Mean <= m.Max && m.StdDev >= 0) {
			t.Fatalf("%+v", m)
		}
	}
}

package dicom

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"testing"
)

func TestTruncatedAnywhere(t *testing.T) {
	native := ctSlice(explicitLE).with(0x00081140, "SQ", nested(2, true))
	rle := native.with(tagPixelData, "OB", fragments{{}, rleFrame(make([]byte, 24), 2)})
	files := map[string][]byte{
		uidRLE:      rle.file(uidRLE),
		uidOther:    rle.file(uidOther),
		"no header": ctSlice(implicitLE).encode(implicitLE),
	}
	for _, syntax := range nativeSyntaxes {
		files[syntax] = ctSlice(encodingOf(syntax)).with(0x00081140, "SQ", nested(2, false)).file(syntax)
	}
	for name, file := range files {
		for n := range len(file) {
			for _, mode := range []PixelMode{SkipPixels, StopBeforePixels, LoadPixels} {
				in, err := Parse(bytes.NewReader(file[:n]), Options{Pixels: mode})
				if err != nil {
					checkNoIdentity(t, err.Error())
					continue
				}
				// Cut exactly between two elements, a file is only shorter: what
				// is missing then is the pixel data. A deflated one may also lose
				// the end mark of the stream, after the last pixel.
				complete := name == uidDeflated && n >= len(file)-4
				if in.HasPixelData && mode != StopBeforePixels && !complete {
					t.Fatalf("%s cut at %d of %d was accepted", name, n, len(file))
				}
			}
		}
	}
}

func TestMalformedStructure(t *testing.T) {
	enc := explicitLE
	h := func(tg tag, vr string, length int) []byte { return appendHeader(nil, enc, tg, vr, length) }
	join := func(parts ...[]byte) []byte { return append(header(uidExplicit), bytes.Join(parts, nil)...) }
	item, itemEnd, seqEnd := h(tagItem, "", openLength), h(tagItemEnd, "", 0), h(tagSequenceEnd, "", 0)
	openSeq := h(0x00081140, "SQ", openLength)
	name := field{0x00100010, "PN", phantomName}.append(nil, enc)
	for label, c := range map[string]struct {
		file []byte
		want error
	}{
		"empty data set":           {join(), ErrMalformed},
		"odd length":               {join(h(0x00100010, "PN", 3), []byte("PHA")), ErrMalformed},
		"undefined text length":    {join(h(0x00100010, "UT", openLength), name), ErrMalformed},
		"invalid representation":   {join(appendTag(nil, enc, 0x00100010), []byte("p\x00\x02\x00AB")), ErrMalformed},
		"stray item":               {join(item), ErrMalformed},
		"stray delimiter in item":  {join(openSeq, item, seqEnd), ErrMalformed},
		"element instead of item":  {join(openSeq, name), ErrMalformed},
		"end of a closed sequence": {join(h(0x00081140, "SQ", 8), seqEnd), ErrMalformed},
		"end of a closed item":     {join(openSeq, h(tagItem, "", 8), itemEnd), ErrMalformed},
		"item past sequence":       {join(h(0x00081140, "SQ", 8), h(tagItem, "", 20), name), ErrMalformed},
		"header past item":         {join(openSeq, h(tagItem, "", 4), name), ErrMalformed},
		"element past item":        {join(openSeq, h(tagItem, "", 10), name), ErrMalformed},
		"open fragment":            {join(h(0x00091001, "OB", openLength), item), ErrMalformed},
		"element in fragments":     {join(h(0x00091001, "OB", openLength), name), ErrMalformed},
		"huge skipped length":      {join(h(0x00091001, "OB", -16)), ErrLimit},
		"huge kept length":         {join(h(0x00100010, "UT", 0x10000000)), ErrLimit},
		"no transfer syntax":       {append(make([]byte, preambleLength), "DICM\x08\x00"...), ErrMalformed},
		"unknown transfer syntax":  {ctSlice(enc).file("2.25.4711"), ErrUnsupportedTransferSyntax},
		"broken meta element":      {append(append(make([]byte, preambleLength), magic...), 2, 0, 0, 0, '?', '?', 0, 0), ErrMalformed},
		"meta element cut short":   {append(append(make([]byte, preambleLength), magic...), appendHeader(nil, enc, 0x00020002, "UI", 20)...), ErrMalformed},
		"broken meta length":       {append(append(make([]byte, preambleLength), magic...), field{0x00020010, "UT", make([]byte, 70000)}.append(nil, enc)...), ErrLimit},
	} {
		t.Run(label, func(t *testing.T) {
			err := parseError(t, c.file, loadPixels)
			var located *ParseError
			if !errors.Is(err, c.want) || !errors.As(err, &located) {
				t.Errorf("got %v, want a located %v", err, c.want)
			}
		})
	}
}

func TestErrorNamesPlace(t *testing.T) {
	file := append(header(uidExplicit), appendHeader(nil, explicitLE, 0x00100010, "PN", 20)...)
	err := parseError(t, file, Options{})
	check(t, "truncated", errors.Is(err, io.ErrUnexpectedEOF), true)
	var located *ParseError
	check(t, "located", errors.As(err, &located), true)
	check(t, "offset", located.Offset, int64(len(header(uidExplicit))))
	check(t, "element", located.Element, "(0010,0010)")
}

func TestDepthBomb(t *testing.T) {
	d := dataset{{0x00081140, "SQ", nested(DefaultMaxDepth, true)}}
	mustParse(t, d.file(uidExplicit), Options{})
	d[0].value = nested(DefaultMaxDepth+1, true)
	check(t, "limit", errors.Is(parseError(t, d.file(uidExplicit), Options{}), ErrLimit), true)

	var bomb []byte
	for range 100_000 {
		bomb = appendHeader(appendHeader(bomb, explicitLE, 0x00081140, "SQ", openLength), explicitLE, tagItem, "", openLength)
	}
	check(t, "bomb", errors.Is(parseError(t, append(header(uidExplicit), bomb...), Options{}), ErrLimit), true)
}

func TestDeflateBomb(t *testing.T) {
	body := dataset{{0x00091001, "OB", make([]byte, 4<<20)}}.encode(explicitLE)
	file := append(header(uidDeflated), deflate(body)...)
	opts := Options{Limits: Limits{MaxBytes: 1 << 20}}
	check(t, "small on disk", len(file) < 1<<16, true)
	check(t, "limit", errors.Is(parseError(t, file, opts), ErrLimit), true)

	// Empty stored blocks consume input and never produce output.
	endless := io.MultiReader(bytes.NewReader(header(uidDeflated)), emptyBlocks{})
	_, err := Parse(endless, opts)
	check(t, "endless input", errors.Is(err, ErrMalformed), true)
	check(t, "broken stream", parseError(t, append(header(uidDeflated), 0xFF, 0xFF, 0xFF), opts) != nil, true)
}

type emptyBlocks struct{}

func (emptyBlocks) Read(p []byte) (int, error) {
	block := []byte{0, 0, 0, 0xFF, 0xFF}
	n := 0
	for n+len(block) <= len(p) {
		n += copy(p[n:], block)
	}
	return n, nil
}

func TestByteLimit(t *testing.T) {
	file := ctSlice(explicitLE).file(uidExplicit)
	for n := int64(1); n < int64(len(file)); n += 7 {
		if err := parseError(t, file, Options{Limits: Limits{MaxBytes: n}}); !errors.Is(err, ErrLimit) {
			t.Fatalf("limit %d: %v", n, err)
		}
	}
	tight := Limits{MaxBytes: int64(len(file)), MaxValueBytes: 64, MaxDepth: 1, MaxPixels: 12}
	in := mustParse(t, file, Options{Pixels: LoadPixels, Limits: tight})
	check(t, "pixels at the limit", in.PixelError(), nil)
	tight.MaxPixels = 11
	in = mustParse(t, file, Options{Pixels: LoadPixels, Limits: tight})
	check(t, "pixels over the limit", errors.Is(in.PixelError(), ErrLimit), true)
}

// A small file that announces a lot must not make the reader allocate it.
func TestAnnouncedSizeIsNotAllocated(t *testing.T) {
	p := picture{rows: 8000, columns: 8000, allocated: 16, stored: 16, photometric: "MONOCHROME2"}
	native := p.fields(identified("CT"), nil).without(tagPixelData).encode(explicitLE)
	native = append(header(uidExplicit), appendHeader(native, explicitLE, tagPixelData, "OW", 128_000_000)...)
	rle := p.fields(identified("CT"), fragments{{}, rleFrame(make([]byte, 64), 2)}).file(uidRLE)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	check(t, "truncated", errors.Is(parseError(t, native, loadPixels), ErrMalformed), true)
	in := mustParse(t, rle, loadPixels)
	if _, err := in.Frame(0); !errors.Is(err, ErrPixelData) {
		t.Error(err)
	}
	runtime.ReadMemStats(&after)
	check(t, "allocated little", after.TotalAlloc-before.TotalAlloc < 4<<20, true)
}

func FuzzParse(f *testing.F) {
	for _, syntax := range nativeSyntaxes {
		f.Add(ctSlice(encodingOf(syntax)).with(0x00081140, "SQ", nested(3, true)).file(syntax))
	}
	f.Add(ctSlice(implicitLE).encode(implicitLE))
	f.Add(ctSlice(explicitLE).with(tagPixelData, "OB", fragments{{}, rleFrame(make([]byte, 24), 2)}).file(uidRLE))
	f.Add(ctSlice(explicitLE).with(tagPixelData, "OB", fragments{{}, {1, 2}}).file(uidOther))
	limits := Limits{MaxBytes: 1 << 20, MaxPixels: 1 << 16}
	f.Fuzz(func(t *testing.T, file []byte) {
		in, err := Parse(bytes.NewReader(file), Options{Pixels: LoadPixels, Limits: limits})
		if err != nil {
			return
		}
		in.ProfileAttributes()
		series := OrderSeries([]*Instance{in, in})
		_ = series.Geometry.Problems()
		_, _ = NewVolume(series)
		for frame := range min(in.Frames(), 3) {
			_, _ = in.Frame(frame)
			_, _ = in.Render(RenderOptions{Frame: frame, MaxEdge: 16})
			_, _ = in.Summarize(frame, SummaryOptions{Bins: 10, HistogramRange: Interval{-1000, 1000}})
		}
	})
}

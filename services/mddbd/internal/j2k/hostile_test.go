package j2k

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
)

// patched returns a stream with bytes replaced, counted from the parameters of
// the first segment of a marker.
func patched(p picture, marker, at int, values ...byte) []byte {
	data := p.encode()
	copy(data[bytes.Index(data, be16(marker))+4+at:], values)
	return data
}

// withHeader returns a stream with the given segments for COD and QCD.
func withHeader(p picture, segments ...[]byte) []byte {
	return slices.Concat(be16(markerSOC), p.siz(), slices.Concat(segments...), be16(markerSOT), make([]byte, 100))
}

func TestRefused(t *testing.T) {
	p := newPicture(20, 20, 12, false)
	tiled := p
	tiled.tileWidth, tiled.tileHeight = 10, 10
	eph := p
	eph.eph = true
	symbols := p
	symbols.style = styleSymbols
	plain := p.encode()
	sot := bytes.Index(plain, be16(markerSOT))
	style := p.styleBytes()
	coc := func(change func(b []byte)) []byte {
		b := slices.Clone(style)
		change(b)
		return withHeader(p, p.cod(), p.qcd(), markerSegment(markerCOC, []byte{0, 0}, b))
	}
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"empty":                    {nil, ErrMalformed},
		"no SOC":                   {plain[2:], ErrMalformed},
		"no SIZ":                   {plain[:2], ErrMalformed},
		"COD before SIZ":           {append(be16(markerSOC), p.cod()...), ErrMalformed},
		"SIZ without length":       {plain[:4], ErrMalformed},
		"segment of no length":     {append(slices.Clone(plain[:4]), 0, 1), ErrMalformed},
		"SIZ cut":                  {plain[:20], ErrMalformed},
		"short SIZ":                {append(be16(markerSOC), markerSegment(markerSIZ, make([]byte, 10))...), ErrMalformed},
		"high throughput":          {patched(p, markerSIZ, 0, 0x40), ErrUnsupported},
		"two components":           {patched(p, markerSIZ, 34, 0, 2), ErrUnsupported},
		"subsampled":               {patched(p, markerSIZ, 37, 2), ErrUnsupported},
		"width":                    {patched(p, markerSIZ, 2, be32(21)...), ErrMismatch},
		"precision":                {patched(p, markerSIZ, 36, 12), ErrMismatch},
		"signedness":               {patched(p, markerSIZ, 36, 0x80|11), ErrMismatch},
		"tile of no size":          {patched(p, markerSIZ, 18, 0, 0, 0, 0), ErrMalformed},
		"tiles after the image":    {patched(p, markerSIZ, 26, be32(1)...), ErrMalformed},
		"a million tiles":          {patched(p, markerSIZ, 18, append(be32(1), be32(1)...)...), ErrMalformed},
		"short COD":                {withHeader(p, markerSegment(markerCOD, []byte{0, 0, 0, 1})), ErrMalformed},
		"progression":              {patched(p, markerCOD, 1, 5), ErrMalformed},
		"no layers":                {patched(p, markerCOD, 2, 0, 0), ErrMalformed},
		"COC only":                 {withHeader(p, p.qcd(), markerSegment(markerCOC, []byte{0, 0}, style)), ErrMalformed},
		"no QCD":                   {withHeader(p, p.cod()), ErrMalformed},
		"COC of component 1":       {withHeader(p, markerSegment(markerCOC, []byte{1, 0}, style)), ErrMalformed},
		"short COC":                {withHeader(p, markerSegment(markerCOC, []byte{0, 0, 1})), ErrMalformed},
		"33 levels":                {coc(func(b []byte) { b[0] = 33 }), ErrMalformed},
		"huge blocks":              {coc(func(b []byte) { b[1], b[2] = 5, 4 }), ErrMalformed},
		"HT blocks":                {coc(func(b []byte) { b[3] = 0x40 }), ErrUnsupported},
		"irreversible":             {coc(func(b []byte) { b[4] = 0 }), ErrUnsupported},
		"missing precincts":        {withHeader(p, markerSegment(markerCOC, []byte{0, 1}, style, []byte{1})), ErrMalformed},
		"empty precinct":           {withHeader(p, markerSegment(markerCOC, []byte{0, 1}, style, []byte{0, 0, 0, 0})), ErrMalformed},
		"QCC of component 1":       {withHeader(p, markerSegment(markerQCC, []byte{1})), ErrMalformed},
		"short QCD":                {withHeader(p, markerSegment(markerQCD, []byte{0})), ErrMalformed},
		"quantized":                {withHeader(p, markerSegment(markerQCD, []byte{2, 0})), ErrUnsupported},
		"too few exponents":        {withTileHeader(p, markerSegment(markerQCD, []byte{0x40, 0x68})), ErrMalformed},
		"too many bit-planes":      {withTileHeader(p, markerSegment(markerQCD, append([]byte{0xE0}, slices.Repeat([]byte{0xF8}, 10)...))), ErrUnsupported},
		"region of interest":       {withHeader(p, markerSegment(0xFF5E, []byte{0, 0, 1})), ErrUnsupported},
		"header cut":               {plain[:sot], ErrMalformed},
		"segment cut":              {plain[:sot-3], ErrMalformed},
		"SOT cut":                  {plain[:sot+4], ErrMalformed},
		"wrong SOT":                {patched(p, markerSOT, -1, 11), ErrMalformed},
		"tile index":               {patched(p, markerSOT, 0, 0, 1), ErrMalformed},
		"tile-part index":          {patched(p, markerSOT, 6, 1), ErrMalformed},
		"tile-part past the end":   {patched(p, markerSOT, 2, 1, 0, 0, 0), ErrMalformed},
		"tile-part too short":      {patched(p, markerSOT, 2, 0, 0, 0, 13), ErrMalformed},
		"open tile-part, no end":   {patched(p, markerSOT, 2, 0, 0, 0, 0)[:len(plain)-2], ErrMalformed},
		"packed packet headers":    {withTileHeader(p, markerSegment(0xFF61, []byte{0})), ErrUnsupported},
		"no EOC":                   {plain[:len(plain)-2], ErrMalformed},
		"no marker after the tile": {append(slices.Clone(plain[:len(plain)-2]), 1, 2), ErrMalformed},
		"missing tile":             {withoutTile(tiled), ErrMalformed},
		"no end of packet header":  {withTileHeader(p, eph.cod()), ErrMalformed},
		"damaged symbols":          {withTileHeader(p, symbols.cod()), ErrMalformed},
		"JP2 without a codestream": {append(slices.Clone(jp2Signature), 0, 0, 0, 7, 'j', 'p', '2', 'h'), ErrMalformed},
		"JP2 with an empty box":    {append(slices.Clone(jp2Signature), 0, 0, 0, 0, 'f', 'r', 'e', 'e'), ErrMalformed},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(c.data, p.Format); !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
		})
	}
}

func withTileHeader(p picture, extra []byte) []byte {
	p.tileExtra = extra
	return p.encode()
}

// withoutTile cuts all tiles after the first.
func withoutTile(p picture) []byte {
	data := p.encode()
	first := bytes.Index(data, be16(markerSOT))
	return append(data[:first+int(data[first+9])+int(data[first+8])<<8], be16(markerEOC)...)
}

func TestOpenTilePartAndWrapper(t *testing.T) {
	p := newPicture(20, 20, 12, false)
	open := append(patched(p, markerSOT, 2, 0, 0, 0, 0), 0) // with a pad byte
	long := append(be32(1), "jp2c"...)
	long = append(append(append(long, 0, 0, 0, 0), be32(len(open)+16)...), open...)
	for name, data := range map[string][]byte{
		"open": open, "long box": slices.Concat(jp2Signature, long),
		"last box": slices.Concat(jp2Signature, be32(0), []byte("jp2c"), open),
	} {
		if got, err := Decode(data, p.Format); err != nil || !slices.Equal(got, p.samples) {
			t.Errorf("%s: %v, or other samples", name, err)
		}
	}
}

func TestTruncatedAnywhere(t *testing.T) {
	p := newPicture(24, 18, 16, true)
	p.tileWidth, p.tileHeight, p.tileParts, p.layers, p.sop, p.eph = 13, 13, 2, 3, true, true
	data := p.encode()
	for n := range len(data) {
		if _, err := Decode(data[:n], p.Format); !errors.Is(err, ErrMalformed) {
			t.Fatalf("cut at %d of %d: %v", n, len(data), err)
		}
	}
	// Cut inside the packets, with headers that agree.
	p = newPicture(24, 18, 16, true)
	data = p.encode()
	sot := bytes.Index(data, be16(markerSOT))
	for n := sot + 14; n < len(data)-2; n++ {
		cut := append(slices.Clone(data[:n]), be16(markerEOC)...)
		copy(cut[sot+6:], be32(n-sot))
		if _, err := Decode(cut, p.Format); !errors.Is(err, ErrMalformed) {
			t.Fatalf("packets cut at %d: %v", n, err)
		}
	}
}

func TestDamagedAnywhere(t *testing.T) {
	for name, data := range goldenFiles(t) {
		r := rand.New(rand.NewPCG(5, 6)) // #nosec G404 -- reproducible test data
		for range 60 {
			bad := slices.Clone(data)
			for range 1 + r.IntN(4) {
				bad[r.IntN(len(bad))] = byte(r.Uint32()) // #nosec G115 -- small numbers of a test image
			}
			// Any outcome but a panic: damage inside a code-block may not show.
			if got, err := Decode(bad, goldenFormat(name)); err == nil && len(got) != 43*31 {
				t.Fatalf("%s: %d samples", name, len(got))
			}
		}
	}
}

// A small stream that announces a lot must not make the decoder allocate it.
func TestAnnouncedSizeIsNotAllocated(t *testing.T) {
	small := newPicture(4, 4, 16, false)
	small.levels = 0
	huge := Format{Width: 8000, Height: 8000, Precision: 16}
	resize := func(p picture) []byte {
		data := p.encode()
		size := append(be32(huge.Width), be32(huge.Height)...)
		copy(data[8:], size)
		copy(data[24:], size)
		return data
	}
	tiny := small
	tiny.precincts, tiny.blockX, tiny.blockY = []byte{0x22}, 2, 2
	manyLayers := small
	manyLayers.layers = 60000
	blocks := small
	blocks.blockX, blocks.blockY = 2, 2
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for name, p := range map[string]picture{"precincts": tiny, "blocks": blocks} {
		if _, err := Decode(resize(p), huge); err == nil {
			t.Errorf("%s were accepted", name)
		}
	}
	few := small.encode()
	copy(few[bytes.Index(few, be16(markerCOD))+6:], be16(manyLayers.layers))
	if _, err := Decode(few, small.Format); !errors.Is(err, ErrMalformed) {
		t.Errorf("layers: %v", err)
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > 4<<20 {
		t.Errorf("allocated %d bytes", used)
	}
}

package dicom

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"
)

const (
	uidJPEGAny   = "1.2.840.10008.1.2.4.57"
	uidJPEGFirst = "1.2.840.10008.1.2.4.70"
)

// noisy fills an image with a slope, noise and the extremes of its precision.
func (j jpegImage) noisy() jpegImage {
	state := j.precision
	below := func(n int) int { // a linear congruential generator
		state = (state*1103515245 + 12345) & 0x7FFFFFFF
		return state >> 16 % n
	}
	top := 1<<j.precision - 1
	j.samples = make([]int, j.rows*j.columns)
	for i := range j.samples {
		switch below(8) {
		case 0:
			j.samples[i] = top
		case 1:
			j.samples[i] = 0
		default:
			j.samples[i] = (i*top/len(j.samples) + below(9)) & top
		}
	}
	return j
}

func (j jpegImage) picture(signed bool) picture {
	allocated := 16
	if j.precision <= 8 {
		allocated = 8
	}
	return picture{
		rows: j.rows, columns: j.columns, allocated: allocated, stored: j.precision,
		signed: signed, photometric: "MONOCHROME2",
	}
}

func TestJPEGLossless(t *testing.T) {
	for _, precision := range []int{2, 8, 12, 16} {
		for predictor := 1; predictor <= maxPredictor; predictor++ {
			for _, restartRows := range []int{0, 1, 2} {
				for _, transform := range []int{0, 1} {
					name := fmt.Sprintf("P%d predictor %d restart %d transform %d", precision, predictor, restartRows, transform)
					j := jpegImage{23, 17, precision, predictor, transform, restartRows, nil}.noisy()
					want := make([]int, len(j.samples))
					for i, v := range j.samples {
						want[i] = v >> transform << transform
					}
					d := j.picture(false).fields(identified("CT"), fragments{{}, j.encode()})
					in := mustParse(t, d.file(uidJPEGAny), loadPixels)
					if got := allValues(t, in); !slices.Equal(got, want) {
						t.Errorf("%s: wrong values", name)
					}
				}
			}
		}
	}
}

// Pixel Representation decides on the sign, whether the encoder coded the stored
// bits or the whole allocated cell.
func TestJPEGSigned(t *testing.T) {
	for _, precision := range []int{12, 16} {
		j := jpegImage{rows: 1, columns: 4, precision: precision, predictor: 1}
		p := j.picture(true)
		p.stored = 12
		want := []int{-2048, -1, 0, 2047}
		for _, v := range want {
			j.samples = append(j.samples, v&(1<<precision-1))
		}
		d := p.fields(identified("CT"), fragments{{}, j.encode()})
		checkSlice(t, "values", allValues(t, mustParse(t, d.file(uidJPEGFirst), loadPixels)), want...)
	}
}

// broken decodes a stream that has to fail with want in every pixel method.
func broken(t *testing.T, p picture, stream []byte, want error) {
	t.Helper()
	stream = append(slices.Clone(stream), make([]byte, len(stream)%2)...)
	d := p.fields(identified("CT"), fragments{{}, stream})
	in := mustParse(t, d.file(uidJPEGFirst), loadPixels)
	_, frameErr := in.Frame(0)
	_, renderErr := in.Render(RenderOptions{})
	for _, err := range []error{frameErr, renderErr} {
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
		checkNoIdentity(t, err.Error())
	}
}

func TestBrokenJPEG(t *testing.T) {
	j := jpegImage{rows: 8, columns: 4, precision: 8, predictor: 1, restartRows: 2}.noisy()
	good := j.encode()
	frame, scan := j.head()
	oversubscribed := jpegSegmentOf(jpegDHT, append(append([]byte{1, 3}, make([]byte, 15)...), 0, 1, 2)...)
	badCategory := jpegSegmentOf(jpegDHT, append(append([]byte{1, 1}, make([]byte, 15)...), 17)...)
	oneCode := jpegSegmentOf(jpegDHT, append(append([]byte{1, 1}, make([]byte, 15)...), 3)...)
	swap := func(old, with []byte) []byte {
		if !bytes.Contains(good, old) {
			t.Fatal("the stream does not have the part to replace")
		}
		return bytes.Replace(good, old, with, 1)
	}
	edit := func(segment []byte, at int, value byte) []byte {
		changed := slices.Clone(segment)
		changed[4+at] = value
		return swap(segment, changed)
	}
	scanWith := func(at int, value byte) []byte { return edit(scan, at, value) }
	cases := map[string]struct {
		stream []byte
		want   error
	}{
		"empty":                {nil, ErrPixelData},
		"no start":             {good[2:], ErrPixelData},
		"only start":           {good[:2], ErrPixelData},
		"no marker":            {[]byte{0xFF, 0xD8, 1, 2, 3, 4}, ErrPixelData},
		"end before scan":      {[]byte{0xFF, 0xD8, 0xFF, 0xD9, 0, 0}, ErrPixelData},
		"segment too long":     {[]byte{0xFF, 0xD8, 0xFF, 0xFE, 0, 9, 0, 0}, ErrPixelData},
		"segment length 1":     {[]byte{0xFF, 0xD8, 0xFF, 0xFE, 0, 1, 0, 0}, ErrPixelData},
		"baseline":             {swap([]byte{0xFF, jpegSOF3}, []byte{0xFF, jpegSOF0}), ErrUnsupportedTransferSyntax},
		"arithmetic":           {swap([]byte{0xFF, jpegSOF3}, []byte{0xFF, 0xCB}), ErrUnsupportedTransferSyntax},
		"three components":     {swap(frame, jpegSegmentOf(jpegSOF3, 8, 0, 8, 0, 4, 3, 1, 17, 0, 2, 17, 0, 3, 17, 0)), ErrUnsupportedPixelFormat},
		"short frame header":   {swap(frame, jpegSegmentOf(jpegSOF3, 8, 0)), ErrPixelData},
		"two frame headers":    {swap(frame, append(slices.Clone(frame), frame...)), ErrPixelData},
		"no frame header":      {swap(frame, nil), ErrPixelData},
		"other rows":           {edit(frame, 2, 7), ErrPixelData},
		"other columns":        {edit(frame, 4, 5), ErrPixelData},
		"precision too low":    {edit(frame, 0, 7), ErrPixelData},
		"precision too high":   {edit(frame, 0, 9), ErrPixelData},
		"table id":             {swap(jpegTable(1), jpegTable(4)), ErrPixelData},
		"table missing":        {swap(jpegTable(1), nil), ErrPixelData},
		"table cut short":      {swap(jpegTable(1), jpegSegmentOf(jpegDHT, 1, 2, 3)), ErrPixelData},
		"table without values": {swap(jpegTable(1), jpegSegmentOf(jpegDHT, append([]byte{1}, jpegCounts...)...)), ErrPixelData},
		"table oversubscribed": {swap(jpegTable(1), oversubscribed), ErrPixelData},
		"table category":       {swap(jpegTable(1), badCategory), ErrPixelData},
		"unknown code":         {swap(jpegTable(1), oneCode), ErrPixelData},
		"scan component":       {scanWith(1, 9), ErrPixelData},
		"scan table":           {scanWith(2, 0x40), ErrPixelData},
		"predictor 0":          {scanWith(3, 0), ErrPixelData},
		"predictor 8":          {scanWith(3, 8), ErrPixelData},
		"point transform":      {scanWith(5, 8), ErrPixelData},
		"short scan header":    {swap(scan, jpegSegmentOf(jpegSOS, 1)), ErrPixelData},
		"interval length":      {swap(jpegSegmentOf(jpegDRI, 0, 8), jpegSegmentOf(jpegDRI, 0)), ErrPixelData},
		"interval in a row":    {swap(jpegSegmentOf(jpegDRI, 0, 8), jpegSegmentOf(jpegDRI, 0, 7)), ErrPixelData},
		"no restart marker":    {swap(jpegSegmentOf(jpegDRI, 0, 8), jpegSegmentOf(jpegDRI, 0, 4)), ErrPixelData},
		"wrong restart marker": {swap([]byte{0xFF, 0xD1}, []byte{0xFF, 0xD2}), ErrPixelData},
		"too little data":      {append(good[:bytes.Index(good, scan)+len(scan)], 1, 2), ErrPixelData},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) { broken(t, j.picture(false), c.stream, c.want) })
	}
}

// A stream cut anywhere before its last sample is an error, not a short image.
func TestTruncatedJPEG(t *testing.T) {
	j := jpegImage{rows: 6, columns: 5, precision: 12, predictor: 4, restartRows: 2}.noisy()
	l := layout{rows: j.rows, columns: j.columns, frames: 1, allocated: 16, stored: 12, levels: 1 << 12}
	good := bytes.TrimRight(j.encode(), "\x00")
	for n := range len(good) - 2 {
		store := pixelStore{layout: l, coding: codingJPEGLossless, fragments: [][]byte{good[:n]}}
		if err := store.eachRow(0, func(int, []uint16) error { return nil }); !errors.Is(err, ErrPixelData) {
			t.Fatalf("cut at %d of %d: %v", n, len(good), err)
		}
	}
}

// Any number of 0xFF may stand before a marker.
func TestJPEGFillBytes(t *testing.T) {
	j := jpegImage{rows: 4, columns: 3, precision: 8, predictor: 1, restartRows: 2}.noisy()
	stream := bytes.Replace(j.encode(), []byte{0xFF, jpegRST0}, []byte{0xFF, 0xFF, 0xFF, jpegRST0}, 1)
	stream = bytes.Replace(stream, []byte{0xFF, jpegSOF3}, []byte{0xFF, 0xFF, 0xFF, jpegSOF3}, 1)
	d := j.picture(false).fields(identified("CT"), fragments{{}, stream})
	checkSlice(t, "values", allValues(t, mustParse(t, d.file(uidJPEGFirst), loadPixels)), j.samples...)
}

func FuzzJPEGLossless(f *testing.F) {
	const rows, columns = 9, 7
	for predictor := 1; predictor <= maxPredictor; predictor++ {
		for _, precision := range []int{8, 12, 16} {
			f.Add(jpegImage{rows, columns, precision, predictor, predictor % 2, predictor % 4, nil}.noisy().encode(), precision)
		}
	}
	f.Fuzz(func(t *testing.T, stream []byte, stored int) {
		stored = 2 + (stored&0xFF)%15
		l := layout{rows: rows, columns: columns, frames: 1, allocated: 16, stored: stored, levels: 1 << stored}
		store := pixelStore{layout: l, coding: codingJPEGLossless, fragments: [][]byte{stream}}
		decoded := 0
		err := store.eachRow(0, func(_ int, codes []uint16) error {
			for _, c := range codes {
				if int(c) >= l.levels {
					t.Fatalf("code %d is outside the lookup tables", c)
				}
			}
			decoded++
			return nil
		})
		if (err == nil) != (decoded == rows) {
			t.Fatalf("%d rows with error %v", decoded, err)
		}
	})
}

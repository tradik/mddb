package dicom

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"
)

// packBits is a plain RLE encoder. It mixes runs, literals and no-ops.
func packBits(data []byte) []byte {
	out := []byte{128}
	for len(data) > 0 {
		run := 1
		for run < len(data) && run < 128 && data[run] == data[0] {
			run++
		}
		if run > 1 {
			out = append(out, byte(257-run), data[0])
			data = data[run:]
			continue
		}
		n := min(3, len(data))
		out = append(append(out, byte((n-1)&0xFF)), data[:n]...)
		data = data[n:]
	}
	return out
}

// rleFrame compresses little-endian cells of the given width in bytes.
func rleFrame(native []byte, width int) []byte {
	head := append32(nil, explicitLE, width)
	var body []byte
	for plane := width - 1; plane >= 0; plane-- {
		var bytes []byte
		for i := plane; i < len(native); i += width {
			bytes = append(bytes, native[i])
		}
		head = append32(head, explicitLE, rleHeaderSize+len(body))
		body = append(body, packBits(bytes)...)
	}
	head = append(head, make([]byte, rleHeaderSize-len(head))...)
	out := append(head, body...)
	return append(out, make([]byte, len(out)%2)...)
}

// pack12 packs pairs of 12-bit cells into three bytes.
func pack12(values ...int) []byte {
	var out []byte
	for i := 0; i < len(values); i += 2 {
		a, b := values[i], 0
		if i+1 < len(values) {
			b = values[i+1]
		}
		out = append(out, byte(a&0xFF), byte((a>>8&0xF|b<<4)&0xFF), byte(b>>4&0xFF))
	}
	return append(out, make([]byte, len(out)%2)...)
}

func allValues(t *testing.T, in *Instance) []int {
	t.Helper()
	var out []int
	for f := range in.Frames() {
		frame, err := in.Frame(f)
		if err != nil {
			t.Fatal(err)
		}
		check(t, "frame number", frame.Number, f+1)
		check(t, "SOP instance", frame.SOPInstanceUID, "2.25.1001")
		for i := range frame.Values {
			out = append(out, frame.Value(i))
		}
	}
	return out
}

func TestPixelFormats(t *testing.T) {
	p := picture{rows: 1, columns: 3, photometric: "MONOCHROME2"}
	shaped := func(allocated, stored int, signed bool) picture {
		p.allocated, p.stored, p.signed = allocated, stored, signed
		return p
	}
	base := identified("CT")
	multi := base.with(0x00280008, "IS", "2")
	eight := []byte{1, 2, 255, 0}
	cases := []struct {
		name   string
		d      dataset
		syntax string
		want   []int
	}{
		{"8 bit", shaped(8, 8, false).fields(base, eight), uidExplicit, []int{1, 2, 255}},
		{"8 bit signed", shaped(8, 8, true).fields(base, eight), uidExplicit, []int{1, 2, -1}},
		{"8 bit in big-endian words", shaped(8, 8, false).fields(base, []byte{2, 1, 0, 255}), uidBig, []int{1, 2, 255}},
		{"8 bit big-endian bytes", shaped(8, 8, false).fields(base, nil).with(tagPixelData, "OB", eight), uidBig, []int{1, 2, 255}},
		{"12 bit packed", shaped(12, 12, false).fields(base, pack12(0x123, 0xABC, 0xFFF)), uidExplicit, []int{0x123, 0xABC, 0xFFF}},
		{"12 bit packed, frames not on byte bounds", shaped(12, 12, true).fields(multi, pack12(1, 2, 3, 0xFFF, 5, 0x800)), uidExplicit, []int{1, 2, 3, -1, 5, -2048}},
		{"12 in 16 bit", shaped(16, 12, false).fields(base, words(explicitLE, 0xF123, 0x0ABC, 0xFFFF)), uidExplicit, []int{0x123, 0xABC, 0xFFF}},
		{"12 in 16 bit signed", shaped(16, 12, true).fields(base, words(explicitLE, 0x0800, 0x0FFF, 0x07FF)), uidExplicit, []int{-2048, -1, 2047}},
		{"high bit 15", shaped(16, 12, false).fields(base, words(explicitLE, 0x123F, 0xABC0, 0xFFF0)).with(0x00280102, "US", u16(15)), uidExplicit, []int{0x123, 0xABC, 0xFFF}},
		{"16 bit unsigned", shaped(16, 16, false).fields(base, words(explicitBE, 0, 32768, 65535)), uidBig, []int{0, 32768, 65535}},
		{"16 bit signed frames", shaped(16, 16, true).fields(multi, words(implicitLE, 0, 0x8000, 0xFFFF, 1, 2, 3)), uidImplicit, []int{0, -32768, -1, 1, 2, 3}},
		{"RLE 16 bit", shaped(16, 16, true).fields(base, fragments{{}, rleFrame(words(explicitLE, 300, 300, 0xFFFF), 2)}), uidRLE, []int{300, 300, -1}},
		{"RLE 8 bit frames", shaped(8, 8, false).fields(multi, fragments{{0, 0, 0, 0}, rleFrame([]byte{7, 7, 7}, 1), rleFrame([]byte{1, 2, 3}, 1)}), uidRLE, []int{7, 7, 7, 1, 2, 3}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := mustParse(t, c.d.file(c.syntax), loadPixels)
			if err := in.PixelError(); err != nil {
				t.Fatal(err)
			}
			checkSlice(t, "values", allValues(t, in), c.want...)
		})
	}
}

// Runs that go on in the next row are not allowed, but occur.
func TestRLERunsAcrossRows(t *testing.T) {
	p := picture{rows: 40, columns: 7, allocated: 16, stored: 16, photometric: "MONOCHROME2"}
	values := make([]int, p.rows*p.columns)
	for i := range values {
		values[i] = i / 50 * 1000
	}
	d := p.fields(identified("CT"), fragments{{}, rleFrame(words(explicitLE, values...), 2)})
	checkSlice(t, "values", allValues(t, mustParse(t, d.file(uidRLE), loadPixels)), values...)
}

func TestEachBand(t *testing.T) {
	in := mustParse(t, ctSlice(explicitLE).file(uidExplicit), loadPixels)
	whole, err := in.Frame(0)
	check(t, "error", err, nil)
	check(t, "slope", *whole.RescaleSlope, 2)
	check(t, "intercept", *whole.RescaleIntercept, -1000)
	for _, rows := range []int{1, 3, 4, 100} {
		var got []uint16
		err := in.EachBand(0, rows, func(first int, values []uint16) error {
			check(t, "first row", first*3, len(got))
			got = append(got, values...)
			return nil
		})
		check(t, "error", err, nil)
		checkSlice(t, "bands", got, whole.Values...)
	}
	stop := errors.New("stop")
	check(t, "visit error", in.EachBand(0, 1, func(int, []uint16) error { return stop }), stop)
	check(t, "bad height", errors.Is(in.EachBand(0, 0, nil), ErrInvalidOption), true)
	check(t, "bad frame", errors.Is(in.EachBand(1, 1, nil), ErrInvalidOption), true)
	_, err = in.Frame(-1)
	check(t, "bad frame", errors.Is(err, ErrInvalidOption), true)
}

func TestNewInstanceFromStoredValues(t *testing.T) {
	original := mustParse(t, ctSlice(explicitLE).file(uidExplicit), loadPixels)
	frame, _ := original.Frame(0)
	var stored []byte
	for _, v := range frame.Values {
		stored = binary.LittleEndian.AppendUint16(stored, v)
	}
	in, err := NewInstance(original.Tech, stored)
	check(t, "error", err, nil)
	want, _ := original.Hounsfield(0)
	got, _ := in.Hounsfield(0)
	checkSlice(t, "HU", got, want...)

	_, err = NewInstance(original.Tech, stored[2:])
	check(t, "wrong size", errors.Is(err, ErrPixelData), true)
	_, err = NewInstance(Technical{}, stored)
	check(t, "missing attributes", errors.Is(err, ErrPixelData), true)
}

func TestHounsfieldOnlyWhenDefined(t *testing.T) {
	ct := ctSlice(explicitLE)
	for name, c := range map[string]struct {
		d    dataset
		want bool
	}{
		"CT without a type": {ct, true},
		"CT with HU":        {ct.with(0x00281054, "LO", "HU"), true},
		"CT unspecified":    {ct.with(0x00281054, "LO", "US"), false},
		"DX":                {ct.with(0x00080060, "CS", "DX"), false},
		"no slope":          {ct.without(0x00281053), false},
	} {
		in := mustParse(t, c.d.file(uidExplicit), loadPixels)
		_, err := in.Hounsfield(0)
		check(t, name, in.Tech.IsHounsfield(), c.want)
		check(t, name, errors.Is(err, ErrNotHounsfield), !c.want)
	}
}

func TestUnusablePixelData(t *testing.T) {
	p := picture{rows: 2, columns: 2, allocated: 16, stored: 16, photometric: "MONOCHROME2"}
	good := p.fields(identified("CT"), make([]byte, 8))
	frame := rleFrame(make([]byte, 8), 2)
	rle := func(f ...[]byte) dataset { return good.with(tagPixelData, "OB", append(fragments{{}}, f...)) }
	eight := picture{rows: 2, columns: 2, allocated: 12, stored: 12, photometric: "MONOCHROME2"}
	cases := []struct {
		name   string
		d      dataset
		syntax string
		want   error
	}{
		{"zero rows", good.with(0x00280010, "US", u16(0)), uidExplicit, ErrPixelData},
		{"zero columns", good.with(0x00280011, "US", u16(0)), uidExplicit, ErrPixelData},
		{"no rows", good.without(0x00280010), uidExplicit, ErrPixelData},
		{"no frames", good.with(0x00280008, "IS", "0"), uidExplicit, ErrPixelData},
		{"huge frame count", good.with(0x00280008, "IS", "2147483647"), uidExplicit, ErrLimit},
		{"huge frame", good.with(0x00280010, "US", u16(65535)).with(0x00280011, "US", u16(65535)), uidExplicit, ErrLimit},
		{"length mismatch", good.with(0x00280008, "IS", "3"), uidExplicit, ErrPixelData},
		{"native in fragments", rle(frame), uidExplicit, ErrPixelData},
		{"color", good.with(0x00280002, "US", u16(3)), uidExplicit, ErrUnsupportedPixelFormat},
		{"palette", good.with(0x00280004, "CS", "PALETTE COLOR"), uidExplicit, ErrUnsupportedPixelFormat},
		{"32 bit", good.with(0x00280100, "US", u16(32)), uidExplicit, ErrUnsupportedPixelFormat},
		{"bits stored", good.with(0x00280101, "US", u16(17)), uidExplicit, ErrPixelData},
		{"high bit", good.with(0x00280102, "US", u16(3)), uidExplicit, ErrPixelData},
		{"RLE 12 bit", eight.fields(identified("CT"), fragments{{}}), uidRLE, ErrUnsupportedPixelFormat},
		{"RLE not in fragments", good, uidRLE, ErrPixelData},
		{"RLE too few fragments", rle(), uidRLE, ErrPixelData},
		{"RLE too many fragments", rle(frame, frame), uidRLE, ErrPixelData},
		{"RLE oversized fragment", rle(append(slices.Clone(frame), make([]byte, 64)...)), uidRLE, ErrPixelData},
		{"no pixels", good.with(tagPixelData, "OW", []byte{}), uidExplicit, ErrNoPixelData},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := mustParse(t, c.d.file(c.syntax), loadPixels)
			check(t, "frames", in.Frames(), 0)
			_, frameErr := in.Frame(0)
			_, huErr := in.Hounsfield(0)
			_, renderErr := in.Render(RenderOptions{})
			for _, err := range []error{in.PixelError(), frameErr, huErr, renderErr} {
				if !errors.Is(err, c.want) {
					t.Errorf("got %v, want %v", err, c.want)
				}
			}
			check(t, "attributes still there", in.Tech.Modality, "CT")
		})
	}
}

// Faults inside a fragment show up when the frame is decoded.
func TestBrokenRLE(t *testing.T) {
	p := picture{rows: 1, columns: 4, allocated: 8, stored: 8, photometric: "MONOCHROME2"}
	segment := func(count, offset int, data ...byte) []byte {
		b := append32(append32(nil, explicitLE, count), explicitLE, offset)
		b = append(append(b, make([]byte, rleHeaderSize-len(b))...), data...)
		return append(b, make([]byte, len(b)%2)...)
	}
	for name, fragment := range map[string][]byte{
		"no header":           {1, 0},
		"segment count":       segment(2, 64, 3, 1, 2, 3, 4),
		"offset in header":    segment(1, 10, 3, 1, 2, 3, 4),
		"offset past end":     segment(1, 1000, 3, 1, 2, 3, 4),
		"empty segment":       segment(1, 64),
		"literal cut short":   segment(1, 64, 3, 1),
		"ends early":          segment(1, 64, 0, 1, 0, 2),
		"repeat without byte": segment(1, 64, 0, 1, 128, 254),
	} {
		t.Run(name, func(t *testing.T) {
			d := p.fields(identified("CT"), fragments{{}, fragment})
			in := mustParse(t, d.file(uidRLE), loadPixels)
			check(t, "frames", in.Frames(), 1)
			_, frameErr := in.Frame(0)
			_, huErr := in.Summarize(0, SummaryOptions{})
			_, renderErr := in.Render(RenderOptions{})
			_, drawErr := in.Render(RenderOptions{Window: &Window{Center: 1, Width: 2}})
			for _, err := range []error{frameErr, huErr, renderErr, drawErr} {
				if !errors.Is(err, ErrPixelData) {
					t.Errorf("got %v", err)
				}
			}
		})
	}
}

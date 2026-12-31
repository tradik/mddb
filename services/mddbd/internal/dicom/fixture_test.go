package dicom

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

// This file is a small DICOM writer. Everything it writes is synthetic: shapes,
// invented UIDs under the 2.25 root and placeholder identities.

const (
	uidImplicit = "1.2.840.10008.1.2"
	uidExplicit = "1.2.840.10008.1.2.1"
	uidDeflated = "1.2.840.10008.1.2.1.99"
	uidBig      = "1.2.840.10008.1.2.2"
	uidRLE      = "1.2.840.10008.1.2.5"
	// uidOther is JPEG-LS, which is not decoded.
	uidOther = "1.2.840.10008.1.2.4.80"

	phantomName      = "TEST^PHANTOM^Q^Dr^Jr"
	phantomID        = "SECRET-4711"
	phantomAccession = "ACC-9001"
	phantomReferrer  = "REFERRER^NOBODY"
	phantomSite      = "NOWHERE CLINIC"
)

// identityMarks are the strings that must never show up in errors or warnings.
var identityMarks = []string{"PHANTOM", "4711", "9001", "REFERRER", "NOBODY", "NOWHERE", "1970"}

// field is one element. value is a string, uint16, []byte, items or fragments.
type field struct {
	tag   tag
	vr    string
	value any
}

// items is a sequence; open writes undefined lengths with delimiters.
type items struct {
	open bool
	list [][]field
}

type fragments [][]byte

type dataset []field

// with returns a copy with the field added in tag order, or replaced.
func (d dataset) with(t tag, vr string, value any) dataset {
	out := d.without(t)
	at, _ := slices.BinarySearchFunc(out, t, func(f field, t tag) int { return int(f.tag) - int(t) })
	return slices.Insert(out, at, field{t, vr, value})
}

func (d dataset) without(t tag) dataset {
	return slices.DeleteFunc(slices.Clone(d), func(f field) bool { return f.tag == t })
}

func appendTag(b []byte, enc encoding, t tag) []byte {
	b = append16(b, enc, int(t>>16))
	return append16(b, enc, int(t&0xFFFF))
}

func append16(b []byte, enc encoding, v int) []byte {
	lo, hi := byte(v&0xFF), byte(v>>8&0xFF)
	if enc.order == binary.BigEndian {
		return append(b, hi, lo)
	}
	return append(b, lo, hi)
}

func append32(b []byte, enc encoding, v int) []byte {
	if enc.order == binary.BigEndian {
		return append16(append16(b, enc, v>>16), enc, v)
	}
	return append16(append16(b, enc, v), enc, v>>16)
}

// openLength writes as 0xFFFFFFFF.
const openLength = -1

func appendHeader(b []byte, enc encoding, t tag, vr string, length int) []byte {
	b = appendTag(b, enc, t)
	if !enc.explicit || t.group() == delimiterGroup {
		return append32(b, enc, length)
	}
	b = append(b, vr...)
	if shortVRs[makeVR(vr[0], vr[1])] {
		return append16(b, enc, length)
	}
	return append32(append(b, 0, 0), enc, length)
}

func (d dataset) encode(enc encoding) []byte {
	var b []byte
	for _, f := range d {
		b = f.append(b, enc)
	}
	return b
}

func (f field) append(b []byte, enc encoding) []byte {
	switch v := f.value.(type) {
	case fragments:
		b = appendHeader(b, enc, f.tag, f.vr, openLength)
		for _, frag := range v {
			b = append(appendHeader(b, enc, tagItem, "", len(frag)), frag...)
		}
		return appendHeader(b, enc, tagSequenceEnd, "", 0)
	case items:
		inner := enc
		if f.vr == "UN" {
			inner = implicitLE
		}
		body := v.encode(inner)
		length := len(body)
		if v.open {
			length = openLength
		}
		return append(appendHeader(b, enc, f.tag, f.vr, length), body...)
	case uint16:
		return append16(appendHeader(b, enc, f.tag, f.vr, 2), enc, int(v))
	case string:
		pad := " "
		if f.vr == "UI" {
			pad = "\x00"
		}
		if len(v)%2 != 0 {
			v += pad
		}
		return append(appendHeader(b, enc, f.tag, f.vr, len(v)), v...)
	default:
		raw := f.value.([]byte)
		return append(appendHeader(b, enc, f.tag, f.vr, len(raw)), raw...)
	}
}

func (s items) encode(enc encoding) []byte {
	var b []byte
	for _, item := range s.list {
		body := dataset(item).encode(enc)
		if s.open {
			b = append(appendHeader(b, enc, tagItem, "", openLength), body...)
			b = appendHeader(b, enc, tagItemEnd, "", 0)
			continue
		}
		b = append(appendHeader(b, enc, tagItem, "", len(body)), body...)
	}
	if s.open {
		b = appendHeader(b, enc, tagSequenceEnd, "", 0)
	}
	return b
}

// header is preamble, magic and meta group for a transfer syntax.
func header(syntax string) []byte {
	meta := dataset{
		{0x00020001, "OB", []byte{0, 1}},
		{0x00020003, "UI", "2.25.7"},
		{tagTransferSyntax, "UI", syntax},
	}.encode(explicitLE)
	b := append(make([]byte, preambleLength), magic...)
	b = field{0x00020000, "UL", append32(nil, explicitLE, len(meta))}.append(b, explicitLE)
	return append(b, meta...)
}

func encodingOf(syntax string) encoding {
	switch syntax {
	case uidImplicit:
		return implicitLE
	case uidBig:
		return explicitBE
	default:
		return explicitLE
	}
}

// file writes a complete Part 10 file.
func (d dataset) file(syntax string) []byte {
	body := d.encode(encodingOf(syntax))
	if syntax == uidDeflated {
		body = deflate(body)
	}
	return append(header(syntax), body...)
}

func deflate(body []byte) []byte {
	var z bytes.Buffer
	w, _ := flate.NewWriter(&z, flate.BestCompression)
	_, _ = w.Write(body)
	_ = w.Close()
	return z.Bytes()
}

func (p picture) fields(d dataset, pixels any) dataset {
	representation := 0
	if p.signed {
		representation = 1
	}
	return d.
		with(0x00280002, "US", u16(1)).
		with(0x00280004, "CS", p.photometric).
		with(0x00280010, "US", u16(p.rows)).
		with(0x00280011, "US", u16(p.columns)).
		with(0x00280100, "US", u16(p.allocated)).
		with(0x00280101, "US", u16(p.stored)).
		with(0x00280102, "US", u16(p.stored-1)).
		with(0x00280103, "US", u16(representation)).
		with(tagPixelData, "OW", pixels)
}

var loadPixels = Options{Pixels: LoadPixels}

func mustParse(t testing.TB, file []byte, opts Options) *Instance {
	t.Helper()
	in, err := Parse(bytes.NewReader(file), opts)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return in
}

// parseError parses a broken file and checks that the error leaks nothing.
func parseError(t testing.TB, file []byte, opts Options) error {
	t.Helper()
	_, err := Parse(bytes.NewReader(file), opts)
	if err == nil {
		t.Fatal("Parse accepted a broken file")
	}
	checkNoIdentity(t, err.Error())
	return err
}

func checkNoIdentity(t testing.TB, messages ...string) {
	t.Helper()
	for _, m := range messages {
		for _, mark := range identityMarks {
			if strings.Contains(m, mark) {
				t.Fatalf("message contains identity %q: %s", mark, m)
			}
		}
	}
}

func check[T comparable](t testing.TB, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func checkSlice[T comparable](t testing.TB, what string, got []T, want ...T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

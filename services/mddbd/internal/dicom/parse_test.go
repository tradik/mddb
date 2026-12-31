package dicom

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

var nativeSyntaxes = []string{uidImplicit, uidExplicit, uidDeflated, uidBig}

func TestSniff(t *testing.T) {
	file := ctSlice(explicitLE).file(uidExplicit)
	check(t, "132 bytes", Sniff(file[:132]), true)
	check(t, "131 bytes", Sniff(file[:131]), false)
	check(t, "other file", Sniff(make([]byte, 200)), false)
}

func TestParseEverySyntax(t *testing.T) {
	for _, syntax := range nativeSyntaxes {
		t.Run(syntax, func(t *testing.T) {
			in := mustParse(t, ctSlice(encodingOf(syntax)).file(syntax), loadPixels)
			tech := in.Tech
			check(t, "syntax", tech.TransferSyntaxUID, syntax)
			check(t, "SOP instance", tech.SOPInstanceUID, "2.25.1001")
			check(t, "study date", tech.StudyDate, "2026-01-31")
			check(t, "study time", tech.StudyTime, "10:15:30")
			check(t, "slice thickness", *tech.SliceThickness, 2.5)
			check(t, "position", *tech.ImagePositionPatient, [3]float64{-10, -20, 30})
			check(t, "orientation", *tech.ImageOrientationPatient, [6]float64{1, 0, 0, 0, 1, 0})
			check(t, "rows", *tech.Rows, 4)
			check(t, "columns", *tech.Columns, 3)
			check(t, "instance number", *tech.InstanceNumber, 7)
			check(t, "absent attribute", tech.KVP == nil, true)
			check(t, "warnings", len(in.Warnings), 0)
			hu, err := in.Hounsfield(0)
			check(t, "error", err, nil)
			checkSlice(t, "HU", hu, -1004, -1002, -1000, -998, -996, -994, -992, -990, -988, -986, -984, -982)
		})
	}
}

func TestIdentityIsSeparate(t *testing.T) {
	in := mustParse(t, ctSlice(explicitLE).file(uidExplicit), Options{})
	want := Identity{
		PatientName: PersonName{Family: "TEST", Given: "PHANTOM", Middle: "Q", Prefix: "Dr", Suffix: "Jr"},
		PatientID:   phantomID, IssuerOfPatientID: phantomSite, PatientBirthDate: "1970-01-01",
		PatientSex: "O", PatientAge: "056Y", AccessionNumber: phantomAccession, InstitutionName: phantomSite,
		ReferringPhysicianName: PersonName{Family: "REFERRER", Given: "NOBODY"},
	}
	if in.Identity != want {
		t.Error("identity does not match the fixture")
	}
	checkNoIdentity(t, fmt.Sprintf("%v %+v", in, in.Identity), fmt.Sprintf("%+v", in.Tech))
}

func TestProfileAttributes(t *testing.T) {
	d := ctSlice(explicitLE).
		with(0x00180010, "LO", "AGENT PHANTOM").
		with(0x00081030, "LO", "").
		with(0x00091001, "LO", "private PHANTOM").
		with(0x50000010, "US", u16(1)).
		with(0x60003000, "OW", []byte{0, 0}).
		with(0x60024000, "LT", "x").
		with(0x00400275, "SQ", items{list: [][]field{{{0x00321064, "SQ", items{list: [][]field{{{0x00102160, "SH", "x"}}}}}}}})
	list := mustParse(t, d.file(uidExplicit), Options{}).ProfileAttributes()
	got := make(map[string]bool, len(list))
	for _, a := range list {
		got[a.Name] = a.Technical
		checkNoIdentity(t, a.Name)
	}
	for name, technical := range map[string]bool{
		"PatientName": false, "PatientID": false, "StudyDate": true, "SOPInstanceUID": true,
		"ContrastBolusAgent": false, "PrivateAttributes": false, "CurveData": false, "OverlayData": false,
		"OverlayComments": false, "EthnicGroup": false, "MediaStorageSOPInstanceUID": false,
	} {
		value, ok := got[name]
		if !ok || value != technical {
			t.Errorf("%s: present %v, technical %v; want technical %v", name, ok, value, technical)
		}
	}
	if _, ok := got["StudyDescription"]; ok {
		t.Error("an empty attribute was listed")
	}
	check(t, "table size", len(profileIndex), 650)
}

func TestPseudonym(t *testing.T) {
	a := Pseudonym([]byte("key"), phantomID)
	check(t, "length", len(a), 32)
	check(t, "stable", Pseudonym([]byte("key"), phantomID), a)
	check(t, "other key differs", Pseudonym([]byte("yek"), phantomID) != a, true)
	check(t, "empty", Pseudonym([]byte("key"), ""), "")
	if _, err := hex.DecodeString(a); err != nil {
		t.Error(err)
	}
}

// Every VR must be stepped over correctly for the attribute behind it to be read.
func TestEveryValueRepresentation(t *testing.T) {
	codes := strings.Fields("AE AS AT CS DA DS DT FL FD IS LO LT PN SH SL SS ST TM UI UL US " +
		"OB OD OF OL OV OW SV UC UN UR UT UV ZZ")
	for _, syntax := range nativeSyntaxes {
		d := dataset{}
		for i, code := range codes {
			d = append(d, field{tag(0x00090000 + i), code, make([]byte, 8)}, field{tag(0x000A0000 + i), code, []byte{}})
		}
		d = append(d, field{0x00180060, "DS", "120"})
		in := mustParse(t, d.file(syntax), Options{})
		check(t, syntax+" KVP", *in.Tech.KVP, 120)
		check(t, "pixels", in.HasPixelData, false)
	}
}

func nested(depth int, open bool) items {
	inner := []field{{0x00080100, "SH", "X"}, {tagPixelData, "OB", []byte{1, 2}}}
	if depth > 1 {
		inner = []field{{0x00081140, "SQ", nested(depth-1, open)}, {0x00180060, "DS", "1"}}
	}
	return items{open: open, list: [][]field{inner, {}}}
}

func TestSequences(t *testing.T) {
	for _, syntax := range nativeSyntaxes {
		for _, open := range []bool{true, false} {
			d := dataset{
				{0x00081140, "SQ", nested(3, open)},
				{0x00081150, "SQ", items{open: open}},
				{0x00180060, "DS", "120"},
			}
			in := mustParse(t, d.file(syntax), Options{})
			check(t, "KVP outside the sequence", *in.Tech.KVP, 120)
			check(t, "nested pixel data", in.HasPixelData, false)
		}
	}
	// UN of undefined length holds Implicit VR, and an icon may be compressed.
	icon := []field{{tagPixelData, "OB", fragments{{}, {1, 2}}}}
	d := dataset{
		{0x00091001, "UN", items{open: true, list: [][]field{{{0x00080100, "SH", "X"}, icon[0]}}}},
		{0x000A1001, "SQ", items{open: true, list: [][]field{icon}}},
		{0x00180060, "DS", "120"},
	}
	check(t, "KVP", *mustParse(t, d.file(uidExplicit), Options{}).Tech.KVP, 120)
}

func TestFileWithoutHeader(t *testing.T) {
	bare := ctSlice(implicitLE).encode(implicitLE)
	in := mustParse(t, bare, loadPixels)
	check(t, "modality", in.Tech.Modality, "CT")
	check(t, "frames", in.Frames(), 1)
	check(t, "warnings", len(in.Warnings), 1)
	for name, file := range map[string][]byte{
		"empty":          nil,
		"text":           []byte(strings.Repeat("just some text ", 20)),
		"explicit":       ctSlice(explicitLE).encode(explicitLE),
		"one element":    dataset{{0x00080060, "CS", "CT"}}.encode(implicitLE),
		"not ascending":  dataset{{0x00080060, "CS", "CT"}, {0x00080016, "UI", "1.2"}}.encode(implicitLE),
		"length too big": append(append32(appendTag(nil, implicitLE, 0x00080060), implicitLE, 5000), bare...),
	} {
		if err := parseError(t, file, Options{}); !errors.Is(err, ErrNotDICOM) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestStopBeforePixels(t *testing.T) {
	d := picture{rows: 512, columns: 512, allocated: 16, stored: 16, photometric: "MONOCHROME2"}.
		fields(identified("CT"), make([]byte, 512*512*2))
	file := d.file(uidExplicit)
	r := bytes.NewReader(file)
	in, err := Parse(r, Options{Pixels: StopBeforePixels})
	check(t, "error", err, nil)
	check(t, "has pixels", in.HasPixelData, true)
	check(t, "rows", *in.Tech.Rows, 512)
	check(t, "read at most one buffer", len(file)-r.Len() <= readBufferSize, true)
	check(t, "pixel error", in.PixelError(), ErrNoPixelData)
	check(t, "frames", in.Frames(), 0)

	compressed := d.with(tagPixelData, "OB", fragments{{}, {1, 2}}).file(uidOther)
	for _, mode := range []PixelMode{StopBeforePixels, SkipPixels, LoadPixels} {
		in := mustParse(t, compressed, Options{Pixels: mode})
		check(t, "compressed", in.PixelError(), ErrUnsupportedTransferSyntax)
		check(t, "rows", *in.Tech.Rows, 512)
	}
}

func TestReaderErrorIsPassedOn(t *testing.T) {
	// The meta group is longer than what is read ahead, so that the error comes
	// up where the bytes are missing.
	file := slices.Concat(header(uidExplicit),
		field{0x00020102, "OB", make([]byte, 2*readBufferSize)}.append(nil, explicitLE),
		ctSlice(explicitLE).encode(explicitLE))
	broken := errors.New("disk gone")
	meta := len(header(uidExplicit)) + 12 + 2*readBufferSize
	for _, n := range []int{0, 100, meta - 9, meta, meta + 1, meta + 6, meta + 30, len(file) - 4} {
		r := io.MultiReader(bytes.NewReader(file[:n]), failingReader{broken})
		if _, err := Parse(r, loadPixels); !errors.Is(err, broken) {
			t.Errorf("after %d bytes: %v", n, err)
		}
	}
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

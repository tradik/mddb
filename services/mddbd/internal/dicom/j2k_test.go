package dicom

import (
	"bytes"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
)

const (
	uidJ2KLossless = "1.2.840.10008.1.2.4.90"
	uidJ2K         = "1.2.840.10008.1.2.4.91"
)

// Two images of 4 by 2 invented pixels, compressed by the test encoder of
// package j2k and padded to an even length.
const (
	j2kSigned16 = "ff4fff5100290000000000040000000200000000000000000000000400000002000000000000000000018f0101" +
		"ff52000c00000001000104040001ff5c00074088909098ff90000a0000000000330001ff93" +
		"c1ff4001000a65a7ecc3ff0602c1ff418161ff44814003961f46df0139bbbc7f07ba7efdb9ffd900"
	j2kUnsigned12 = "ff4fff5100290000000000040000000200000000000000000000000400000002000000000000000000010b0101" +
		"ff52000c00000001000104040001ff5c00074068707078ff90000a00000000002b0001ff93" +
		"c3f60405c1763fc3f90487f2091ff80020038d065f096a97d70710ac16ffd900"
)

var (
	signedPicture   = picture{rows: 2, columns: 4, allocated: 16, stored: 16, signed: true, photometric: "MONOCHROME2"}
	unsignedPicture = picture{rows: 2, columns: 4, allocated: 16, stored: 12, photometric: "MONOCHROME2"}
	signedValues    = []int{-32768, 32767, -1000, 0, 1, 232, -1768, 7232}
	unsignedValues  = []int{0, 4095, 1, 2, 3, 1000, 2000, 3000}
)

func j2kStream(t testing.TB, digits string) []byte {
	t.Helper()
	b, err := hex.DecodeString(digits)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestJPEG2000(t *testing.T) {
	ct := identified("CT").with(0x00281052, "DS", "-24").with(0x00281053, "DS", "2").with(0x00281054, "LO", "HU")
	in := mustParse(t, signedPicture.fields(ct, fragments{{}, j2kStream(t, j2kSigned16)}).file(uidJ2KLossless), loadPixels)
	checkSlice(t, "signed values", allValues(t, in), signedValues...)
	hu, err := in.Hounsfield(0)
	check(t, "error", err, nil)
	for i, v := range signedValues {
		check(t, "Hounsfield units", hu[i], float32(2*v-24))
	}

	in = mustParse(t, unsignedPicture.fields(identified("CT"), fragments{{}, j2kStream(t, j2kUnsigned12)}).file(uidJ2K), loadPixels)
	checkSlice(t, "unsigned values", allValues(t, in), unsignedValues...)
}

func TestJPEG2000FramesInFragments(t *testing.T) {
	s := j2kStream(t, j2kUnsigned12)
	parts := fragments{{}, s[:60], s[60:], s[:20], s[20:40], s[40:]}
	d := unsignedPicture.fields(identified("CT").with(0x00280008, "IS", "2"), parts)
	in := mustParse(t, d.file(uidJ2KLossless), loadPixels)
	check(t, "frames", in.Frames(), 2)
	checkSlice(t, "values", allValues(t, in), append(slices.Clone(unsignedValues), unsignedValues...)...)
}

func TestJPEG2000Refused(t *testing.T) {
	good := j2kStream(t, j2kUnsigned12)
	lossy := slices.Clone(good)
	lossy[bytes.Index(lossy, []byte{0xFF, 0x52})+13] = 0 // the irreversible wavelet
	wide, deep, signed := unsignedPicture, unsignedPicture, unsignedPicture
	wide.rows, wide.columns = 4, 2
	deep.stored = 16
	signed.signed = true
	for name, c := range map[string]struct {
		p      picture
		stream []byte
		want   error
	}{
		"other size":       {wide, good, ErrPixelData},
		"other precision":  {deep, good, ErrPixelData},
		"other signedness": {signed, good, ErrPixelData},
		"cut short":        {unsignedPicture, good[:len(good)-10], ErrPixelData},
		"lossy":            {unsignedPicture, lossy, ErrUnsupportedTransferSyntax},
	} {
		t.Run(name, func(t *testing.T) {
			in := mustParse(t, c.p.fields(identified("CT"), fragments{{}, c.stream}).file(uidJ2K), loadPixels)
			check(t, "frames", in.Frames(), 1)
			if _, err := in.Frame(0); !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
		})
	}
}

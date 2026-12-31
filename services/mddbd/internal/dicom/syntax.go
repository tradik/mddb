package dicom

import (
	"encoding/binary"
	"strings"
)

type pixelCoding int

const (
	codingNative pixelCoding = iota
	codingRLE
	codingJPEGLossless
	codingJPEG2000
	codingUnsupported
)

// transferSyntax is what a Transfer Syntax UID means to the reader.
type transferSyntax struct {
	enc      encoding
	deflated bool
	coding   pixelCoding
}

var transferSyntaxes = map[string]transferSyntax{
	"1.2.840.10008.1.2":      {enc: implicitLE},
	"1.2.840.10008.1.2.1":    {enc: explicitLE},
	"1.2.840.10008.1.2.1.99": {enc: explicitLE, deflated: true},
	"1.2.840.10008.1.2.2":    {enc: explicitBE},
	"1.2.840.10008.1.2.5":    {enc: explicitLE, coding: codingRLE},
	// Lossless JPEG with any predictor, and with the first one only.
	"1.2.840.10008.1.2.4.57": {enc: explicitLE, coding: codingJPEGLossless},
	"1.2.840.10008.1.2.4.70": {enc: explicitLE, coding: codingJPEGLossless},
	// JPEG 2000, lossless only and any; of the latter only lossless streams decode.
	"1.2.840.10008.1.2.4.90": {enc: explicitLE, coding: codingJPEG2000},
	"1.2.840.10008.1.2.4.91": {enc: explicitLE, coding: codingJPEG2000},
	// JPIP Referenced Deflate: the pixels live elsewhere, the data set is deflated.
	"1.2.840.10008.1.2.4.95":  {enc: explicitLE, deflated: true, coding: codingUnsupported},
	"1.2.840.10008.1.2.4.205": {enc: explicitLE, deflated: true, coding: codingUnsupported},
}

// compressedImageRoot covers JPEG, JPEG-LS, JPEG 2000, HTJ2K, JPEG XL and MPEG:
// all are Explicit VR Little Endian outside the pixel data (PS3.5 section A.4).
const compressedImageRoot = "1.2.840.10008.1.2.4."

func lookupSyntax(uid string) (transferSyntax, error) {
	if uid == "" {
		return transferSyntax{}, malformed("the transfer syntax is missing")
	}
	if s, ok := transferSyntaxes[uid]; ok {
		return s, nil
	}
	if strings.HasPrefix(uid, compressedImageRoot) {
		return transferSyntax{enc: explicitLE, coding: codingUnsupported}, nil
	}
	return transferSyntax{}, ErrUnsupportedTransferSyntax
}

const (
	acrProbeLength = 4 << 10
	// acrMaxLength is far above any length found in the first two elements and
	// far below what the letters of an explicit VR read as.
	acrMaxLength = 1 << 10
)

// looksLikeBareDataSet recognizes old exports that start directly with group
// 0008 in Implicit VR Little Endian. Two consecutive plausible headers in
// ascending order are required, so other files are not taken for one.
func looksLikeBareDataSet(head []byte) bool {
	first, length, ok := bareHeader(head)
	if !ok {
		return false
	}
	second, _, ok := bareHeader(head[min(8+length, len(head)):])
	return ok && second > first
}

func bareHeader(b []byte) (elementNumber uint16, length int, ok bool) {
	if len(b) < 8 || binary.LittleEndian.Uint16(b) != 0x0008 {
		return 0, 0, false
	}
	n := binary.LittleEndian.Uint32(b[4:])
	return binary.LittleEndian.Uint16(b[2:]), int(n), n%2 == 0 && n <= acrMaxLength
}

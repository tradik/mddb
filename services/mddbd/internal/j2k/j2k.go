// Package j2k decodes losslessly compressed JPEG 2000 images of one component
// and up to 16 bits, the form medical grayscale images take. Annexes named in
// the comments are those of ITU-T T.800 (ISO/IEC 15444-1).
//
// Every coding option of a reversible codestream is read: tiles and tile-parts,
// quality layers, precincts, the five progression orders and all code-block
// styles. The irreversible wavelet, several components, regions of interest,
// progression order changes, packed packet headers and the extensions of other
// parts of the standard are refused with ErrUnsupported.
package j2k

import (
	"errors"
	"fmt"
)

// Errors a caller can test for with errors.Is.
var (
	// ErrMalformed: the codestream breaks the rules or ends early.
	ErrMalformed = errors.New("broken JPEG 2000 codestream")
	// ErrMismatch: the codestream holds another kind of image than expected.
	ErrMismatch = errors.New("the JPEG 2000 codestream does not match the image")
	// ErrUnsupported: the codestream uses a feature that is not decoded.
	ErrUnsupported = errors.New("JPEG 2000 feature not supported")
)

func malformed(reason string) error { return fmt.Errorf("%w: %s", ErrMalformed, reason) }

func unsupported(feature string) error { return fmt.Errorf("%w: %s", ErrUnsupported, feature) }

func mismatch(what string) error { return fmt.Errorf("%w: %s", ErrMismatch, what) }

var errTruncated = malformed("the data ends early")

// maxPrecision is the largest sample Decode can return.
const maxPrecision = 16

// Format is the image a caller expects. Memory is bounded by its size, so it
// must come from a source the caller has checked.
type Format struct {
	Width, Height int
	// Precision is the number of bits of a sample, 1 to 16.
	Precision int
	Signed    bool
}

// Decode returns the samples of a codestream, row by row from the top left.
// Each is counted from the lowest value of the format: that is the value itself
// for an unsigned image, and the value plus 2^(Precision-1) for a signed one.
// The codestream may be wrapped in a JP2 file.
func Decode(data []byte, want Format) ([]uint16, error) {
	data, err := unwrap(data)
	if err != nil {
		return nil, err
	}
	s, err := parseStream(data, want)
	if err != nil {
		return nil, err
	}
	var d tileDecoder
	var out []uint16
	for i := range s.tiles {
		plane, err := d.decode(s, i)
		if err != nil {
			return nil, err
		}
		if out == nil {
			// Only now is it known that there is data behind the size.
			out = make([]uint16, want.Width*want.Height)
		}
		s.place(out, plane, s.siz.tile(i))
	}
	return out, nil
}

// place shifts the samples of a tile to unsigned (Annex G.1) and copies them
// into the image. What lies outside the precision is clamped.
func (s *stream) place(out []uint16, plane []int32, t rect) {
	width := s.siz.image.width()
	half := int32(1) << (s.siz.precision - 1)
	top := 2*half - 1
	for y := range t.height() {
		row := out[(t.y0-s.siz.image.y0+y)*width+t.x0-s.siz.image.x0:]
		for x, v := range plane[y*t.width() : (y+1)*t.width()] {
			row[x] = uint16(min(max(v, -half), top-half) + half) // #nosec G115 -- clamped to at most 16 bits
		}
	}
}

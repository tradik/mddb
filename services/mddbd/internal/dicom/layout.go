package dicom

import (
	"fmt"
	"math"
)

// layout describes grayscale pixel data (PS3.3 section C.7.6.3, PS3.5 section 8).
//
// Inside the package a pixel is a 16-bit code: its stored value minus min. Codes
// index lookup tables of size levels, so every conversion is computed once per
// level and not once per pixel.
type layout struct {
	rows, columns, frames int
	allocated, stored     int
	shift                 int
	signed                bool
	min                   int
	levels                int
}

func (l layout) framePixels() int { return l.rows * l.columns }

// nativeBytes is the size of all frames uncompressed, without the pad byte.
func (l layout) nativeBytes() int64 {
	return (int64(l.framePixels())*int64(l.frames)*int64(l.allocated) + 7) / 8
}

func newLayout(t *Technical, maxPixels int64) (layout, error) {
	if err := checkGrayscale(t); err != nil {
		return layout{}, err
	}
	for _, v := range []*int{t.Rows, t.Columns, t.BitsAllocated, t.BitsStored, t.HighBit, t.PixelRepresentation} {
		if v == nil {
			return layout{}, fmt.Errorf("%w: a required pixel attribute is missing", ErrPixelData)
		}
	}
	l := layout{
		rows: *t.Rows, columns: *t.Columns, frames: 1,
		allocated: *t.BitsAllocated, stored: *t.BitsStored,
		signed: *t.PixelRepresentation == 1,
	}
	if t.NumberOfFrames != nil {
		l.frames = *t.NumberOfFrames
	}
	if err := l.checkSize(maxPixels); err != nil {
		return layout{}, err
	}
	if err := l.checkBits(*t.HighBit); err != nil {
		return layout{}, err
	}
	l.shift = *t.HighBit + 1 - l.stored
	l.levels = 1 << l.stored
	if l.signed {
		l.min = -l.levels / 2
	}
	return l, nil
}

func checkGrayscale(t *Technical) error {
	if t.SamplesPerPixel != nil && *t.SamplesPerPixel != 1 {
		return fmt.Errorf("%w: more than one sample per pixel", ErrUnsupportedPixelFormat)
	}
	switch t.PhotometricInterpretation {
	case "", photometricInverse, "MONOCHROME2":
		return nil
	default:
		return fmt.Errorf("%w: the image is not grayscale", ErrUnsupportedPixelFormat)
	}
}

func (l layout) checkSize(maxPixels int64) error {
	if l.rows <= 0 || l.columns <= 0 || l.frames <= 0 {
		return fmt.Errorf("%w: no rows, columns or frames", ErrPixelData)
	}
	// Divided, not multiplied: the product of all three can overflow.
	perColumn := maxPixels / int64(l.rows)
	if int64(l.columns) > perColumn || int64(l.frames) > perColumn/int64(l.columns) {
		return fmt.Errorf("%w: too many pixels", ErrLimit)
	}
	return nil
}

func (l layout) checkBits(highBit int) error {
	if l.allocated != 8 && l.allocated != 12 && l.allocated != 16 {
		return fmt.Errorf("%w: %d bits allocated", ErrUnsupportedPixelFormat, l.allocated)
	}
	if l.stored < 1 || l.stored > l.allocated || highBit < l.stored-1 || highBit >= l.allocated {
		return fmt.Errorf("%w: bits stored and high bit do not fit the bits allocated", ErrPixelData)
	}
	return nil
}

// code extracts the stored bits of an allocated cell. Flipping the sign bit of a
// two's complement number is the same as subtracting its minimum.
func (l layout) code(cell uint16) uint16 {
	mask := uint16(math.MaxUint16) >> (16 - l.stored)
	c := cell >> l.shift & mask
	if l.signed {
		c ^= 1 << (l.stored - 1)
	}
	return c
}

// bits returns the stored value of a code as 16 bits, sign-extended.
func (l layout) bits(code uint16) uint16 {
	if l.signed {
		return code - 1<<(l.stored-1)
	}
	return code
}

// table evaluates f for the stored value of every code.
func table[T any](l layout, f func(stored int) T) []T {
	out := make([]T, l.levels)
	for i := range out {
		out[i] = f(l.min + i)
	}
	return out
}

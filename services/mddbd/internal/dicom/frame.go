package dicom

import (
	"fmt"
	"math"
)

// StoredFrame is one frame as the file stores it, before any rescaling.
type StoredFrame struct {
	// SOPInstanceUID and Number, which counts from 1 as in DICOM references,
	// identify the frame.
	SOPInstanceUID string
	Number         int
	Rows, Columns  int
	// Values holds the pixels row by row from the top left. Bits outside Bits
	// Stored are removed. When Signed is set, each is a sign-extended two's
	// complement number.
	Values []uint16
	Signed bool
	// RescaleSlope and RescaleIntercept turn a stored value v into
	// v*slope + intercept; nil when the file has none.
	RescaleSlope, RescaleIntercept *float64
}

// Value returns the i-th stored value as a number.
func (f *StoredFrame) Value(i int) int {
	v := int(f.Values[i])
	if f.Signed && v >= 1<<15 {
		v -= 1 << 16
	}
	return v
}

// Frames returns how many frames of pixels are loaded.
func (in *Instance) Frames() int {
	if in.pixels.err != nil {
		return 0
	}
	return in.pixels.layout.frames
}

// PixelError returns why the pixel methods cannot work, nil when they can. When
// Parse was not asked for pixels it is ErrNoPixelData if they could be read, and
// the actual obstacle if not. A fault inside compressed data only shows on decoding.
func (in *Instance) PixelError() error { return in.pixels.err }

// Frame decodes the stored values of one frame, counted from zero, into a new
// slice. EachBand does the same without holding the frame.
func (in *Instance) Frame(frame int) (StoredFrame, error) {
	out := StoredFrame{
		SOPInstanceUID: in.Tech.SOPInstanceUID,
		Number:         frame + 1,
		Rows:           in.pixels.layout.rows,
		Columns:        in.pixels.layout.columns,
		Signed:         in.pixels.layout.signed,
		RescaleSlope:   in.Tech.RescaleSlope, RescaleIntercept: in.Tech.RescaleIntercept,
	}
	err := in.pixels.eachRow(frame, func(_ int, codes []uint16) error {
		for _, c := range codes {
			out.Values = append(out.Values, in.pixels.layout.bits(c))
		}
		return nil
	})
	if err != nil {
		return StoredFrame{}, err
	}
	return out, nil
}

// EachBand decodes a frame in bands of up to rows rows and hands them to visit
// from the top, in the form of StoredFrame.Values. The slice is reused, so one
// band is all the memory it takes. An error from visit stops it and is returned.
func (in *Instance) EachBand(frame, rows int, visit func(firstRow int, values []uint16) error) error {
	if rows <= 0 {
		return fmt.Errorf("%w: band height", ErrInvalidOption)
	}
	l := in.pixels.layout
	var band []uint16
	return in.pixels.eachRow(frame, func(row int, codes []uint16) error {
		for _, c := range codes {
			band = append(band, l.bits(c))
		}
		height := len(band) / l.columns
		if height < rows && row+1 < l.rows {
			return nil
		}
		err := visit(row+1-height, band)
		band = band[:0]
		return err
	})
}

// Hounsfield returns a frame in Hounsfield units, or ErrNotHounsfield when the
// file does not define them; see Technical.IsHounsfield.
func (in *Instance) Hounsfield(frame int) ([]float32, error) {
	if in.pixels.err == nil && !in.Tech.IsHounsfield() {
		return nil, ErrNotHounsfield
	}
	return mapFrame(&in.pixels, frame, nil, table(in.pixels.layout, func(stored int) float32 {
		return float32(in.Tech.rescaled(stored))
	}))
}

// mapFrame converts a frame through a lookup table and appends it to dst.
func mapFrame[T any](p *pixelStore, frame int, dst []T, lut []T) ([]T, error) {
	err := p.eachRow(frame, func(_ int, codes []uint16) error {
		for _, c := range codes {
			dst = append(dst, lut[c])
		}
		return nil
	})
	return dst, err
}

// maxStoredPixels only keeps the size arithmetic from overflowing.
const maxStoredPixels = 1 << 40

// NewInstance rebuilds an Instance from attributes and stored values, so that
// frames kept elsewhere can be rendered and measured again. stored holds
// StoredFrame.Values as little-endian 16-bit words, all frames in a row, and is
// used without a copy. Of t, Rows, Columns and PixelRepresentation are required;
// the attributes that describe bits are set to match stored. A cut-out region is
// passed with its own Rows and Columns.
func NewInstance(t Technical, stored []byte) (*Instance, error) {
	bits, highBit := 16, 15
	t.BitsAllocated, t.BitsStored, t.HighBit = &bits, &bits, &highBit
	l, err := newLayout(&t, maxStoredPixels)
	if err != nil {
		return nil, err
	}
	if l.nativeBytes() != int64(len(stored)) {
		return nil, errPixelLength
	}
	native := nativePixels{[][]byte{stored}, math.MaxInt}
	return &Instance{Tech: t, HasPixelData: true, pixels: pixelStore{layout: l, native: native}}, nil
}

package segment

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// FromLabels splits a label volume into one mask per requested value. The
// volume is one byte per voxel, row by row and slice by slice, uncompressed;
// its slices must be in the order of the series the masks are for, which the
// data cannot tell. A value that does not occur gives an empty mask, and other
// values are ignored.
//
// It holds one slice and the masks. A volume of the wrong length is
// ErrLabelSize; reading stops at the first byte too many.
func FromLabels(dims Dims, r io.Reader, values []uint8) (map[uint8]*Mask, error) {
	if err := dims.validate(); err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%w: no label value", ErrOptions)
	}
	masks := make(map[uint8]*Mask, len(values))
	var byValue [256]*Mask
	for _, value := range values {
		byValue[value] = newMask(dims)
		masks[value] = byValue[value]
	}
	sliceBytes := int64(dims.Rows) * int64(dims.Columns)
	expected := sliceBytes * int64(dims.Slices)
	source := bufio.NewReader(r)
	labels := make([]byte, sliceBytes)
	for slice := range dims.Slices {
		size, err := io.ReadFull(source, labels)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("%w: expected %d bytes, got %d",
				ErrLabelSize, expected, int64(slice)*sliceBytes+int64(size))
		}
		if err != nil {
			return nil, fmt.Errorf("segment: read labels: %w", err)
		}
		splitSlice(&byValue, slice, labels)
	}
	switch _, err := source.ReadByte(); {
	case err == nil:
		return nil, fmt.Errorf("%w: expected %d bytes, got at least %d", ErrLabelSize, expected, expected+1)
	case !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("segment: read labels: %w", err)
	}
	return masks, nil
}

// splitSlice sets the voxels of one slice in the masks of their labels.
func splitSlice(byValue *[256]*Mask, slice int, labels []byte) {
	for i, label := range labels {
		mask := byValue[label]
		if mask == nil {
			continue
		}
		if mask.planes[slice] == nil {
			mask.planes[slice] = mask.newPlane()
		}
		mask.set(mask.planes[slice], i/mask.columns, i%mask.columns)
	}
}

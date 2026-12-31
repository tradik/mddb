package segment

import "fmt"

const (
	wordBytes  = wordBits / 8
	valueBytes = 2
)

// MaskBytes returns the memory the bits of one mask take at most. Every row
// takes whole words of 64 voxels, so a narrow volume needs far more than a bit
// per voxel: one with a single column needs 8 bytes for each. For dimensions
// that are not valid it returns 0.
func MaskBytes(dims Dims) int64 {
	if dims.validate() != nil {
		return 0
	}
	l := dims.layout()
	return int64(dims.Slices) * int64(l.rows) * int64(l.words) * wordBytes
}

// GrowBytes returns the memory Grow needs at most, the mask it returns
// included. Slices outside the box take none: count only those inside. The
// most is reached by a region that comes near every slice.
//
// It is one slice of values and a number of bitsets of MaskBytes each: the
// voxels in range, the region, and the words that wait to be visited. Opening
// adds the sets left by every erosion, and what it cut off is counted with two
// more.
func GrowBytes(dims Dims, openingRadius int) int64 {
	if dims.validate() != nil {
		return 0
	}
	bitsets := 3
	if openingRadius > 0 {
		bitsets = 5 + openingRadius
	}
	return int64(bitsets)*MaskBytes(dims) + int64(dims.Rows)*int64(dims.Columns)*valueBytes
}

// checkMemory refuses a resolved request that may need more than MaxBytes.
func (o Options) checkMemory(dims Dims) error {
	dims.Slices = o.Box.Slices.End - o.Box.Slices.Start
	if needed := GrowBytes(dims, o.OpeningRadius); needed > o.MaxBytes {
		return fmt.Errorf("%w: up to %d bytes of memory, the limit is %d", ErrTooLarge, needed, o.MaxBytes)
	}
	return nil
}

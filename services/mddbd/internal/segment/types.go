package segment

import (
	"context"
	"errors"
	"fmt"
)

// Errors a caller can tell apart with errors.Is.
var (
	// ErrOptions marks dimensions, options or a spacing outside their
	// documented range.
	ErrOptions = errors.New("segment: invalid options")
	// ErrSeedOutside marks a seed outside the volume or outside the box.
	ErrSeedOutside = errors.New("segment: seed outside the volume or box")
	// ErrSeedOutOfRange marks a seed whose own value is outside the value range
	// or is the padding value.
	ErrSeedOutOfRange = errors.New("segment: value at the seed is outside the range")
	// ErrSeedRemoved means the structure at a seed is thinner than the opening
	// radius allows.
	ErrSeedRemoved = errors.New("segment: opening radius is too large for the structure at the seed")
	// ErrUnbounded means the region is not a bounded structure: it reached
	// MaxVoxels or MaxWork, or lies against the border. The Report has the numbers.
	ErrUnbounded = errors.New("segment: region is not bounded")
	// ErrTooLarge means that growing in this volume may need more memory than
	// MaxBytes. Fewer slices in the box or a smaller opening radius need less.
	ErrTooLarge = errors.New("segment: volume is too large")
	// ErrCorruptMask marks an encoded slice that is damaged, or belongs to a
	// mask of another size.
	ErrCorruptMask = errors.New("segment: corrupt mask")
	// ErrLabelSize marks a label volume of another length than its dimensions
	// need.
	ErrLabelSize = errors.New("segment: label volume has the wrong size")
)

// MaxDimension is the largest number of slices, rows or columns.
const MaxDimension = 1<<16 - 1

// Dims is the size of a volume in voxels.
type Dims struct {
	Slices, Rows, Columns int
}

func (d Dims) validate() error {
	for _, size := range []int{d.Slices, d.Rows, d.Columns} {
		if size < 1 || size > MaxDimension {
			return fmt.Errorf("%w: volume of %d slices × %d rows × %d columns, each must be 1 to %d",
				ErrOptions, d.Slices, d.Rows, d.Columns, MaxDimension)
		}
	}
	return nil
}

// box returns the whole volume.
func (d Dims) box() Box {
	return Box{Slices: Range{0, d.Slices}, Rows: Range{0, d.Rows}, Columns: Range{0, d.Columns}}
}

// Voxel is a place in a volume, counted from 0.
type Voxel struct {
	Slice, Row, Column int
}

// Range selects the indices Start ≤ i < End. In Options the zero Range selects
// all.
type Range struct {
	Start, End int
}

func (r Range) contains(index int) bool { return index >= r.Start && index < r.End }

// isEdge reports whether index is the first or the last of the range.
func (r Range) isEdge(index int) bool { return index == r.Start || index == r.End-1 }

// Box is a part of a volume.
type Box struct {
	Slices, Rows, Columns Range
}

func (b Box) contains(v Voxel) bool {
	return b.Slices.contains(v.Slice) && b.Rows.contains(v.Row) && b.Columns.contains(v.Column)
}

// SliceReader delivers the rescaled values of a volume.
type SliceReader interface {
	// ReadSlice fills dst, Rows×Columns values in row-major order, with the
	// slice at index. Slices are asked for in any order and may be asked for
	// again. dst is reused between calls.
	ReadSlice(ctx context.Context, index int, dst []int16) error
}

// readSlice reads one slice after checking for cancellation.
func readSlice(ctx context.Context, reader SliceReader, index int, dst []int16) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := reader.ReadSlice(ctx, index, dst); err != nil {
		return fmt.Errorf("segment: read slice %d: %w", index, err)
	}
	return nil
}

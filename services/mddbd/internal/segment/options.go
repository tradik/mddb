package segment

import (
	"fmt"
	"math"
)

// Defaults and limits of Options.
const (
	DefaultMaxVoxels         = 16 << 20
	DefaultMaxBorderFraction = 0.25
	MaxOpeningRadius         = 3
	// DefaultMaxBytes is twice what 512×512×2000 voxels need with the largest
	// opening radius.
	DefaultMaxBytes = 1 << 30
	// DefaultWorkPerVoxel times the voxels a region can have, at most MaxVoxels
	// and those of the volume, is the default of MaxWork. Filling needs less in
	// the worst case, a path one voxel wide, so no bounded region is refused.
	DefaultWorkPerVoxel = 8
)

// Options selects the region Grow extracts and says when to refuse it. A zero
// limit means its default.
type Options struct {
	// Seeds are voxels of the wanted structure, at least one. Seeds in
	// separate components select all of those components.
	Seeds []Voxel
	// Min and Max enclose the voxels with Min ≤ value ≤ Max. They are ignored
	// when Tolerance is set.
	Min, Max int
	// Tolerance above 0 derives the range from the volume: the mean of the
	// 3×3×3 neighbourhoods of the seeds, without padding, ± Tolerance.
	Tolerance int
	// Box limits the growth. The zero Box, or a zero Range in it, is all of
	// the volume.
	Box Box
	// Within limits the growth to the voxels of a mask of the same volume; nil
	// is no limit.
	Within *Mask
	// Padding is the value outside the scanned field. Such voxels never belong
	// to the region.
	Padding *int16
	// OpeningRadius, 0 to MaxOpeningRadius voxels, cuts bridges to neighbouring
	// tissue: only places where an octahedron of this radius fits into the
	// voxels in range are kept. Everything outside the volume or box counts as
	// out of range, so leave a margin around the structure. Counting what was
	// cut off reads the slices those pieces reach.
	OpeningRadius int
	// MaxVoxels is the size at which a region counts as unbounded.
	MaxVoxels int64
	// MaxBorderFraction, above 0 to 1, is the largest accepted part of the
	// region's surface voxels that lies on the border of the volume or box.
	// 1 accepts every region. A volume or box that is one slice, row or column
	// thick is all border and needs 1.
	MaxBorderFraction float64
	// MaxWork is the number of words of 64 voxels that filling the region may
	// look at before the region counts as unbounded. Counting the pieces that
	// opening cut off may look at as many again.
	MaxWork int64
	// MaxBytes is the memory, as GrowBytes counts it for the slices of the box,
	// above which the request is refused before anything is allocated or read.
	MaxBytes int64
}

// resolve checks the options and fills in the defaults.
func (o Options) resolve(dims Dims) (Options, error) {
	if err := dims.validate(); err != nil {
		return o, err
	}
	if o.MaxVoxels == 0 {
		o.MaxVoxels = DefaultMaxVoxels
	}
	if o.MaxBorderFraction == 0 {
		o.MaxBorderFraction = DefaultMaxBorderFraction
	}
	if o.MaxWork == 0 {
		voxels := int64(dims.Slices) * int64(dims.Rows) * int64(dims.Columns)
		o.MaxWork = DefaultWorkPerVoxel * min(voxels, max(o.MaxVoxels, 0))
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	switch {
	case len(o.Seeds) == 0:
		return o, fmt.Errorf("%w: no seed", ErrOptions)
	case o.Tolerance < 0:
		return o, fmt.Errorf("%w: tolerance %d is negative", ErrOptions, o.Tolerance)
	case o.Tolerance == 0 && o.Min > o.Max:
		return o, fmt.Errorf("%w: value range %d to %d is empty", ErrOptions, o.Min, o.Max)
	case o.OpeningRadius < 0 || o.OpeningRadius > MaxOpeningRadius:
		return o, fmt.Errorf("%w: opening radius %d, must be 0 to %d", ErrOptions, o.OpeningRadius, MaxOpeningRadius)
	case o.MaxVoxels < 0:
		return o, fmt.Errorf("%w: maximum of %d voxels is negative", ErrOptions, o.MaxVoxels)
	case o.MaxWork < 0:
		return o, fmt.Errorf("%w: maximum of %d words of work is negative", ErrOptions, o.MaxWork)
	case o.MaxBytes < 0:
		return o, fmt.Errorf("%w: maximum of %d bytes is negative", ErrOptions, o.MaxBytes)
	case o.Within != nil && o.Within.dims != dims:
		return o, fmt.Errorf("%w: the mask to grow within is of another volume", ErrOptions)
	case !(o.MaxBorderFraction > 0 && o.MaxBorderFraction <= 1):
		return o, fmt.Errorf("%w: border fraction %g, must be above 0 and at most 1", ErrOptions, o.MaxBorderFraction)
	}
	if err := o.Box.resolve(dims.box()); err != nil {
		return o, err
	}
	for i, seed := range o.Seeds {
		if !o.Box.contains(seed) {
			return o, fmt.Errorf("%w: seed %d at slice %d, row %d, column %d",
				ErrSeedOutside, i, seed.Slice, seed.Row, seed.Column)
		}
	}
	return o, o.checkMemory(dims)
}

// resolve replaces zero ranges by those of whole and checks the others.
func (b *Box) resolve(whole Box) error {
	axes := []struct {
		name  string
		given *Range
		whole Range
	}{
		{"slices", &b.Slices, whole.Slices},
		{"rows", &b.Rows, whole.Rows},
		{"columns", &b.Columns, whole.Columns},
	}
	for _, axis := range axes {
		if *axis.given == (Range{}) {
			*axis.given = axis.whole
		}
		if given := *axis.given; given.Start < 0 || given.End > axis.whole.End || given.Start >= given.End {
			return fmt.Errorf("%w: box %s %d to %d, must be a part of 0 to %d",
				ErrOptions, axis.name, given.Start, given.End, axis.whole.End)
		}
	}
	return nil
}

// valueRange is a range of voxel values, both ends included.
type valueRange struct {
	min, max int
}

func (r valueRange) contains(value int16) bool { return int(value) >= r.min && int(value) <= r.max }

// around returns the whole numbers within tolerance of mean.
func around(mean float64, tolerance int) valueRange {
	tolerance = min(tolerance, math.MaxUint16) // wider than all values
	return valueRange{
		min: int(math.Ceil(mean - float64(tolerance))),
		max: int(math.Floor(mean + float64(tolerance))),
	}
}

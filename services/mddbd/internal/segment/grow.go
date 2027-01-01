package segment

import (
	"context"
	"fmt"
)

// Report says how a region was grown. After an error it holds what was known
// by then.
type Report struct {
	// Min and Max are the value range used, both ends included.
	Min int `json:"min"`
	Max int `json:"max"`
	// Voxels is the size of the region, or the size reached when growing
	// stopped.
	Voxels int64 `json:"voxels"`
	// LimitReached is true when growing stopped at MaxVoxels.
	LimitReached bool `json:"limitReached"`
	// WorkLimitReached is true when growing stopped at MaxWork.
	WorkLimitReached bool `json:"workLimitReached"`
	// SurfaceVoxels have at least one neighbour outside the region.
	// BorderVoxels are those on the border of the volume or box, and
	// BorderFraction is their part of the surface.
	SurfaceVoxels  int64   `json:"surfaceVoxels"`
	BorderVoxels   int64   `json:"borderVoxels"`
	BorderFraction float64 `json:"borderFraction"`
	// RemovedComponents counts the separate pieces that opening cut off the
	// region, tiny ones included, and RemovedVoxels their size. Counting stops
	// at MaxVoxels or MaxWork; RemovedLimited then marks both as lower bounds.
	RemovedComponents int   `json:"removedComponents"`
	RemovedVoxels     int64 `json:"removedVoxels"`
	RemovedLimited    bool  `json:"removedLimited"`
	// PaddingExcluded is true when voxels in the value range were left out
	// because they hold the padding value.
	PaddingExcluded bool `json:"paddingExcluded"`
}

// Grow extracts the voxels that are connected to the seeds and lie in the value
// range. The mask is nil whenever an error is returned. The error is that of
// ctx after a cancellation and wraps that of reader when a slice cannot be
// read; the other errors are those of this package.
//
// A slice is read at most once for growing and, with a Tolerance, once more
// around the seeds.
func Grow(ctx context.Context, dims Dims, reader SliceReader, opts Options) (*Mask, Report, error) {
	var report Report
	opts, err := opts.resolve(dims)
	if err != nil {
		return nil, report, err
	}
	raw := make([]int16, dims.Rows*dims.Columns)
	values, err := chooseRange(ctx, dims, reader, opts, raw)
	if err != nil {
		return nil, report, err
	}
	report.Min, report.Max = values.min, values.max

	source := &candidates{
		layout: dims.layout(), reader: reader, box: opts.Box,
		values: values, padding: opts.Padding, within: opts.Within, raw: raw,
	}
	mask, err := extract(ctx, dims, newPlaneSet(dims.Slices, source.build), opts, &report)
	report.PaddingExcluded = source.paddingExcluded
	if err != nil {
		return nil, report, err
	}
	return mask, report, nil
}

// extract grows the region in the set of candidates.
func extract(ctx context.Context, dims Dims, whole *planeSet, opts Options, report *Report) (*Mask, error) {
	if err := checkSeeds(ctx, whole, dims.layout(), opts.Seeds, ErrSeedOutOfRange); err != nil {
		return nil, err
	}
	mask, err := growOpened(ctx, dims, whole, opts, report)
	if err != nil {
		return nil, err
	}
	if err := report.measure(ctx, mask, opts.Box); err != nil {
		return nil, err
	}
	report.LimitReached = report.Voxels >= opts.MaxVoxels
	if report.LimitReached {
		return nil, fmt.Errorf("%w: it reached the limit of %d voxels", ErrUnbounded, opts.MaxVoxels)
	}
	if report.WorkLimitReached {
		return nil, fmt.Errorf("%w: it reached the limit of %d words of work", ErrUnbounded, opts.MaxWork)
	}
	if report.BorderFraction > opts.MaxBorderFraction {
		return nil, fmt.Errorf("%w: %d of %d surface voxels lie on the border of the volume or box",
			ErrUnbounded, report.BorderVoxels, report.SurfaceVoxels)
	}
	if opts.OpeningRadius > 0 {
		err = report.countRemoved(ctx, whole, mask, opts)
	}
	return mask, err
}

// checkSeeds returns problem for the first seed that is not in the set.
func checkSeeds(ctx context.Context, set *planeSet, l layout, seeds []Voxel, problem error) error {
	for i, seed := range seeds {
		p, err := set.plane(ctx, seed.Slice)
		if err != nil {
			return err
		}
		if !l.isSet(p, seed.Row, seed.Column) {
			return fmt.Errorf("%w: seed %d", problem, i)
		}
	}
	return nil
}

// chooseRange returns the value range of the options, or the one that
// Tolerance asks for.
func chooseRange(ctx context.Context, dims Dims, reader SliceReader, opts Options, raw []int16) (valueRange, error) {
	if opts.Tolerance == 0 {
		return valueRange{opts.Min, opts.Max}, nil
	}
	bySlice := make(map[int][]Voxel)
	for _, seed := range opts.Seeds {
		for slice := max(0, seed.Slice-1); slice <= min(dims.Slices-1, seed.Slice+1); slice++ {
			bySlice[slice] = append(bySlice[slice], seed)
		}
	}
	var sum, count int64
	for slice, seeds := range bySlice {
		if err := readSlice(ctx, reader, slice, raw); err != nil {
			return valueRange{}, err
		}
		for _, seed := range seeds {
			s, n := sumAround(raw, dims, seed, opts.Padding)
			sum, count = sum+s, count+n
		}
	}
	if count == 0 {
		return valueRange{}, fmt.Errorf("%w: only padding around the seeds", ErrSeedOutOfRange)
	}
	return around(float64(sum)/float64(count), opts.Tolerance), nil
}

// sumAround adds up the values of a slice at a seed and next to it, without padding.
func sumAround(raw []int16, dims Dims, seed Voxel, padding *int16) (sum, count int64) {
	for row := max(0, seed.Row-1); row <= min(dims.Rows-1, seed.Row+1); row++ {
		for column := max(0, seed.Column-1); column <= min(dims.Columns-1, seed.Column+1); column++ {
			value := raw[row*dims.Columns+column]
			if padding == nil || value != *padding {
				sum += int64(value)
				count++
			}
		}
	}
	return sum, count
}

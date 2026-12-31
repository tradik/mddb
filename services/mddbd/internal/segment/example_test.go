package segment_test

import (
	"context"
	"fmt"

	"mddb/internal/segment"
)

// scan is a volume with a cube of 40 HU in surroundings of -100 HU.
type scan struct{ dims segment.Dims }

func (s scan) ReadSlice(_ context.Context, index int, dst []int16) error {
	inside := func(i int) bool { return i >= 5 && i < 15 }
	for i := range dst {
		dst[i] = -100
		if inside(index) && inside(i/s.dims.Columns) && inside(i%s.dims.Columns) {
			dst[i] = 40
		}
	}
	return nil
}

// maskSlices presents a mask as slices of 0 and 1. A surface of the values
// 1 to 1 in it is the surface of the mask.
type maskSlices struct{ mask *segment.Mask }

func (m maskSlices) ReadSlice(_ context.Context, index int, dst []int16) error {
	clear(dst)
	columns := m.mask.Dims().Columns
	for _, run := range m.mask.Slice(index) {
		for column := run.Start; column < run.End; column++ {
			dst[run.Row*columns+column] = 1
		}
	}
	return nil
}

func Example() {
	ctx := context.Background()
	volume := scan{segment.Dims{Slices: 20, Rows: 20, Columns: 20}}
	mask, report, err := segment.Grow(ctx, volume.dims, volume, segment.Options{
		Seeds:     []segment.Voxel{{Slice: 10, Row: 10, Column: 10}},
		Tolerance: 25,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%d voxels from %d to %d\n", report.Voxels, report.Min, report.Max)

	stats, err := segment.Measure(ctx, mask, volume, &segment.Spacing{Slice: 3, Row: 0.7, Column: 0.7})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("mean %.0f, %.0f mm³\n", stats.Mean, *stats.VolumeMm3)

	binary := make([]int16, 20*20)
	if err := (maskSlices{mask}).ReadSlice(ctx, 10, binary); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(binary[10*20+4], binary[10*20+5])
	// Output:
	// 1000 voxels from 15 to 65
	// mean 40, 1470 mm³
	// 0 1
}

func ExampleMask_EncodeSlice() {
	volume := scan{segment.Dims{Slices: 20, Rows: 20, Columns: 20}}
	mask, _, err := segment.Grow(context.Background(), volume.dims, volume, segment.Options{
		Seeds: []segment.Voxel{{Slice: 10, Row: 10, Column: 10}},
		Min:   0,
		Max:   80,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	stored := map[int][]byte{}
	for slice := range volume.dims.Slices {
		if data := mask.EncodeSlice(slice); data != nil {
			stored[slice] = data
		}
	}

	restored, err := segment.NewMask(volume.dims)
	if err != nil {
		fmt.Println(err)
		return
	}
	for slice, data := range stored {
		if err := restored.DecodeSliceInto(data, slice); err != nil {
			fmt.Println(err)
			return
		}
	}
	fmt.Println(len(stored), "slices,", restored.Count(), "voxels")
	// Output: 10 slices, 1000 voxels
}

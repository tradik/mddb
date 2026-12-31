package segment

import (
	"context"
	"testing"
)

// memoryVolume serves slices that are already in memory, so that a benchmark
// measures this package and not the reader.
type memoryVolume [][]int16

func (m memoryVolume) ReadSlice(_ context.Context, index int, dst []int16) error {
	copy(dst, m[index])
	return nil
}

// BenchmarkGrow extracts a kidney-sized ellipsoid of about 150 000 voxels.
func BenchmarkGrow(b *testing.B) {
	dims := Dims{Slices: 300, Rows: 512, Columns: 512}
	center := Voxel{150, 280, 170}
	s := newScene(dims, paint(ellipsoid(center, 46, 32, 24.5)))
	volume := make(memoryVolume, dims.Slices)
	for slice := range volume {
		volume[slice] = make([]int16, dims.Rows*dims.Columns)
		if err := s.ReadSlice(b.Context(), slice, volume[slice]); err != nil {
			b.Fatal(err)
		}
	}
	for name, radius := range map[string]int{"plain": 0, "opening1": 1, "opening3": 3} {
		b.Run(name, func(b *testing.B) {
			opts := tissueFrom(center)
			opts.OpeningRadius = radius
			b.ReportAllocs()
			var voxels int64
			for b.Loop() {
				_, report, err := Grow(b.Context(), dims, volume, opts)
				if err != nil {
					b.Fatal(err)
				}
				voxels = report.Voxels
			}
			b.ReportMetric(float64(voxels), "voxels")
		})
	}
}

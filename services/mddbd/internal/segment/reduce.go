package segment

import (
	"context"
	"math"
)

// Reduce makes a volume smaller by averaging blocks of neighbouring voxels, for
// work that has no memory for all of them. Voxels at the far edges that fill no
// block are left out, so that every block is a mean of as many places.
type Reduce struct {
	// Slices and InPlane are the voxels of a block, 1 or more.
	Slices, InPlane int
}

// Dims is the size of the smaller volume.
func (r Reduce) Dims(d Dims) Dims {
	return Dims{Slices: d.Slices / r.Slices, Rows: d.Rows / r.InPlane, Columns: d.Columns / r.InPlane}
}

// Spacing is that of the smaller volume.
func (r Reduce) Spacing(s Spacing) Spacing {
	return Spacing{Slice: s.Slice * float64(r.Slices), Row: s.Row * float64(r.InPlane), Column: s.Column * float64(r.InPlane)}
}

// Centre is the place of the smaller volume's first voxel in the whole one.
func (r Reduce) Centre() Point { return r.Point(Point{}) }

// Point leads from the smaller volume to the whole one.
func (r Reduce) Point(p Point) Point {
	back := func(at float64, factor int) float64 { return at*float64(factor) + float64(factor-1)/2 }
	return Point{Slice: back(p.Slice, r.Slices), Row: back(p.Row, r.InPlane), Column: back(p.Column, r.InPlane)}
}

// Enlarge brings a mask of the smaller volume to the whole one of the given size.
func (r Reduce) Enlarge(m *Mask, dims Dims) *Mask {
	out := newMask(dims)
	for slice := range m.planes {
		for _, run := range m.Slice(slice) {
			for row := run.Row * r.InPlane; row < (run.Row+1)*r.InPlane; row++ {
				for s := slice * r.Slices; s < (slice+1)*r.Slices; s++ {
					out.Add(s, Run{Row: row, Start: run.Start * r.InPlane, End: run.End * r.InPlane})
				}
			}
		}
	}
	return out
}

// Mask is the mask of the whole volume in the smaller one: the blocks at least half
// of which belong to it.
func (r Reduce) Mask(m *Mask) *Mask {
	dims := r.Dims(m.dims)
	out := newMask(dims)
	counts, half := make([]int, dims.Rows*dims.Columns), r.Slices*r.InPlane*r.InPlane
	for slice := range dims.Slices {
		clear(counts)
		for s := slice * r.Slices; s < (slice+1)*r.Slices; s++ {
			r.countSlice(m.Slice(s), dims, counts)
		}
		for i, n := range counts {
			if 2*n >= half {
				out.Add(slice, Run{Row: i / dims.Columns, Start: i % dims.Columns, End: i%dims.Columns + 1})
			}
		}
	}
	return out
}

// countSlice adds the voxels of a slice of a mask to the counts of their blocks. dims
// are those of the smaller volume.
func (r Reduce) countSlice(runs []Run, dims Dims, counts []int) {
	for _, run := range runs {
		for column := run.Start; column < run.End; column++ {
			if row, column := run.Row/r.InPlane, column/r.InPlane; row < dims.Rows && column < dims.Columns {
				counts[row*dims.Columns+column]++
			}
		}
	}
}

// Reader averages the slices of a reader of the whole volume with the given size.
// Values that hold no image, up to void or equal to padding, are left out of the
// means. A block with fewer than half its values is filled with void.
func (r Reduce) Reader(whole SliceReader, dims Dims, void int16, padding *int16) SliceReader {
	small := r.Dims(dims)
	n := small.Rows * small.Columns
	return &reducedReader{
		Reduce: r, whole: whole, dims: dims, small: small, void: void, padding: padding,
		raw: make([]int16, dims.Rows*dims.Columns), sums: make([]int32, n), counts: make([]int32, n),
	}
}

// ReaderBytes is the memory of a Reader.
func (r Reduce) ReaderBytes(dims Dims) int64 {
	small := r.Dims(dims)
	return 2*int64(dims.Rows)*int64(dims.Columns) + 8*int64(small.Rows)*int64(small.Columns)
}

type reducedReader struct {
	Reduce

	whole        SliceReader
	dims, small  Dims
	void         int16
	padding      *int16
	raw          []int16
	sums, counts []int32
}

// ReadSlice implements SliceReader. Like other readers it is for one caller at a
// time.
func (r *reducedReader) ReadSlice(ctx context.Context, index int, dst []int16) error {
	clear(r.sums)
	clear(r.counts)
	for slice := index * r.Slices; slice < (index+1)*r.Slices; slice++ {
		if err := r.whole.ReadSlice(ctx, slice, r.raw); err != nil {
			return err
		}
		r.add()
	}
	half := int32(r.Slices * r.InPlane * r.InPlane) // #nosec G115 -- a few voxels each way
	for i, n := range r.counts {
		dst[i] = r.void
		if 2*n >= half {
			dst[i] = int16(math.Round(float64(r.sums[i]) / float64(n))) // #nosec G115 -- a mean of int16 values
		}
	}
	return nil
}

// add counts the slice read last.
func (r *reducedReader) add() {
	for row := range r.small.Rows * r.InPlane {
		values := r.raw[row*r.dims.Columns:][:r.small.Columns*r.InPlane]
		at := row / r.InPlane * r.small.Columns
		for column, v := range values {
			if v <= r.void || r.padding != nil && v == *r.padding {
				continue
			}
			r.sums[at+column/r.InPlane] += int32(v)
			r.counts[at+column/r.InPlane]++
		}
	}
}

// Reduction says in a result that the volume was made smaller for it.
type Reduction struct {
	FactorInPlane int `json:"factorInPlane"`
	FactorSlices  int `json:"factorSlices"`
	// VoxelMm is the size of the averaged voxels.
	VoxelMm VoxelMm `json:"voxelMm"`
	// Reason is a sentence for the reader of the result.
	Reason string `json:"reason"`
	// Limit is for whoever runs the server.
	Limit MemoryLimit `json:"limit"`
}

// VoxelMm is the size of a voxel in mm.
type VoxelMm struct {
	Slice  float64 `json:"slice"`
	Row    float64 `json:"row"`
	Column float64 `json:"column"`
}

// MemoryLimit is the setting that kept an analysis from using the whole volume.
type MemoryLimit struct {
	Setting    string `json:"setting"`
	LimitBytes int64  `json:"limitBytes"`
	// NeededBytes would be enough for the whole volume.
	NeededBytes int64 `json:"neededBytes"`
}

package locate

import (
	"context"

	"mddb/internal/segment"
)

// allowed are the voxels that may belong to the organ: those of the region,
// what it encloses, such as vessels, cysts and stones, and one cell around it
// where the values fall off towards fat. A cell of the same density beside the
// region belongs to a neighbour the search has cut off, so it is left out.
func (w *window) allowed(dims segment.Dims, c *candidate) *segment.Mask {
	region := w.SetOf(c.cells)
	w.FillSlices(region)
	w.FillHoles(region)
	wider := append([]bool(nil), region...)
	for i, in := range region {
		if !in {
			continue
		}
		w.Neighbours(i, func(j int) {
			wider[j] = wider[j] || float64(w.values[j]) < c.middle-c.tolerance
		})
	}
	return w.voxels(dims, wider)
}

// voxels is the mask of the voxels in the cells of a set.
func (w *window) voxels(dims segment.Dims, set []bool) *segment.Mask {
	// Of each axis of the series, the patient axis it follows and the cell of
	// every index.
	var follows [3]int
	var cells [3][]int
	offset, size := [3]int{w.x0, w.y0, w.z0}, [3]int{w.NX, w.NY, w.NZ}
	for patient, axis := range w.source.axis {
		follows[axis] = patient
		cells[axis] = w.source.cells(patient, offset[patient]+size[patient])
		for i := range cells[axis] {
			cells[axis][i] -= offset[patient]
		}
	}
	mask, _ := segment.NewMask(dims) // the dimensions are those of the grid
	for slice, bySlice := range cells[0] {
		for row, byRow := range cells[1] {
			if bySlice < 0 || byRow < 0 {
				continue
			}
			var at [3]int
			at[follows[0]], at[follows[1]] = bySlice, byRow
			drawRow(mask, slice, row, dims.Columns, func(column int) bool {
				at[follows[2]] = cells[2][column]
				return at[follows[2]] >= 0 && set[w.Index(at[0], at[1], at[2])]
			})
		}
	}
	return mask
}

// drawRow adds the runs of columns of a row that lie inside to a mask.
func drawRow(mask *segment.Mask, slice, row, columns int, inside func(column int) bool) {
	start := -1
	for column := range columns {
		in := inside(column)
		switch {
		case in && start < 0:
			start = column
		case !in && start >= 0:
			mask.Add(slice, segment.Run{Row: row, Start: start, End: column})
			start = -1
		}
	}
	if start >= 0 {
		mask.Add(slice, segment.Run{Row: row, Start: start, End: columns})
	}
}

// averager delivers the values of a series averaged over a box of voxels about
// as large as a cell. A threshold in them gives an even surface, which one in
// the noisy values of thin slices does not.
type averager struct {
	reader segment.SliceReader
	dims   segment.Dims
	// slices, rows and columns are how far the box reaches to each side.
	slices, rows, columns int
	// kept are the slices read last, averaged within the slice.
	kept map[int][]int16
	free [][]int16
	raw  []int16
	sums []int32
}

func newAverager(s Series, m mapping) *averager {
	a := &averager{reader: s.Reader, dims: s.Dims, kept: map[int][]int16{}}
	for patient, axis := range m.axis {
		*[3]*int{&a.slices, &a.rows, &a.columns}[axis] = m.factor[patient] / 2
	}
	return a
}

// ReadSlice implements segment.SliceReader.
func (a *averager) ReadSlice(ctx context.Context, index int, dst []int16) error {
	first, last := max(0, index-a.slices), min(a.dims.Slices-1, index+a.slices)
	for slice, values := range a.kept {
		if slice < first || slice > last {
			a.free = append(a.free, values)
			delete(a.kept, slice)
		}
	}
	if a.sums == nil {
		a.sums = make([]int32, len(dst))
		a.raw = make([]int16, len(dst))
	}
	clear(a.sums)
	for slice := first; slice <= last; slice++ {
		if a.kept[slice] == nil {
			if err := a.read(ctx, slice); err != nil {
				return err
			}
		}
		for i, v := range a.kept[slice] {
			a.sums[i] += int32(v)
		}
	}
	count := int32(last - first + 1) // #nosec G115 -- a few slices
	for i, sum := range a.sums {
		dst[i] = int16(sum / count) // #nosec G115 -- a mean of int16 values
	}
	return nil
}

// read keeps a slice, averaged along its rows and then its columns.
func (a *averager) read(ctx context.Context, slice int) error {
	if err := a.reader.ReadSlice(ctx, slice, a.raw); err != nil {
		return err
	}
	var values []int16
	if last := len(a.free) - 1; last >= 0 {
		values, a.free = a.free[last], a.free[:last]
	} else {
		values = make([]int16, len(a.raw))
	}
	for i, v := range a.raw {
		a.raw[i] = max(v, airValue)
	}
	for row := range a.dims.Rows {
		start := row * a.dims.Columns
		runningMean(values[start:start+a.dims.Columns], a.raw[start:start+a.dims.Columns], 1, a.columns)
	}
	copy(a.raw, values)
	for column := range a.dims.Columns {
		runningMean(values[column:], a.raw[column:], a.dims.Columns, a.rows)
	}
	a.kept[slice] = values
	return nil
}

// runningMean writes to dst the mean of the values of src within reach places,
// for a line of values stride apart.
func runningMean(dst, src []int16, stride, reach int) {
	count := (len(src) + stride - 1) / stride
	var sum, n int32
	for i := -reach; i < count; i++ {
		if enters := i + reach; enters < count {
			sum, n = sum+int32(src[enters*stride]), n+1
		}
		if leaves := i - reach - 1; leaves >= 0 {
			sum, n = sum-int32(src[leaves*stride]), n-1
		}
		if i >= 0 {
			dst[i*stride] = int16(sum / n) // #nosec G115 -- a mean of int16 values
		}
	}
}

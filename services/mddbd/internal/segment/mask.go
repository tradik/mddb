package segment

import "math/bits"

// Mask is a set of voxels of a volume. It is safe for concurrent reading.
type Mask struct {
	dims Dims
	layout
	planes []plane
}

// NewMask returns an empty mask, to be filled with DecodeSliceInto.
func NewMask(dims Dims) (*Mask, error) {
	if err := dims.validate(); err != nil {
		return nil, err
	}
	return newMask(dims), nil
}

func newMask(dims Dims) *Mask {
	return &Mask{dims: dims, layout: dims.layout(), planes: make([]plane, dims.Slices)}
}

// Run is a stretch of neighbouring pixels in one row: the columns
// Start ≤ column < End.
type Run struct {
	Row, Start, End int
}

// Add puts a run of pixels of one slice, which must lie in the volume, into the
// mask.
func (m *Mask) Add(slice int, run Run) {
	if m.planes[slice] == nil {
		m.planes[slice] = m.newPlane()
	}
	for column := run.Start; column < run.End; column++ {
		m.set(m.planes[slice], run.Row, column)
	}
}

// Dims returns the size of the volume the mask belongs to.
func (m *Mask) Dims() Dims { return m.dims }

// Count returns the number of voxels.
func (m *Mask) Count() int64 {
	var total int64
	for _, p := range m.planes {
		total += p.count()
	}
	return total
}

// At reports whether a voxel belongs to the mask; outside the volume none does.
func (m *Mask) At(slice, row, column int) bool {
	return m.dims.box().contains(Voxel{slice, row, column}) && m.isSet(m.planes[slice], row, column)
}

// Bounds returns the smallest box around the mask, and false when the mask is
// empty.
func (m *Mask) Bounds() (Box, bool) {
	var box Box
	var runs []Run
	found := false
	for slice, p := range m.planes {
		if p.orNil() == nil {
			continue
		}
		for row := range m.rows {
			runs = m.appendRuns(runs[:0], p, row)
			if len(runs) == 0 {
				continue
			}
			part := Box{Range{slice, slice + 1}, Range{row, row + 1}, Range{runs[0].Start, runs[len(runs)-1].End}}
			if !found {
				box, found = part, true
			}
			box.Slices.include(part.Slices)
			box.Rows.include(part.Rows)
			box.Columns.include(part.Columns)
		}
	}
	return box, found
}

func (r *Range) include(other Range) {
	r.Start, r.End = min(r.Start, other.Start), max(r.End, other.End)
}

// Slice returns the pixels of one slice, by row and then by column. An empty
// slice and an index outside the volume give none.
func (m *Mask) Slice(index int) []Run { return m.runs(m.at(index)) }

// Outline returns the pixels of one slice that have at least one of their 4
// neighbours in the slice outside the mask. The edge of the image counts as
// outside, so an outline is always closed.
func (m *Mask) Outline(index int) []Run {
	p := m.at(index)
	return m.runs(p.without(m.erode(p, p, p)))
}

// at returns the plane of a slice, nil outside the volume.
func (m *Mask) at(index int) plane {
	if index < 0 || index >= len(m.planes) {
		return nil
	}
	return m.planes[index]
}

// runs lists the set bits of p.
func (l layout) runs(p plane) []Run {
	var out []Run
	for row := range l.rows {
		out = l.appendRuns(out, p, row)
	}
	return out
}

// appendRuns appends the runs of one row to out. A slice can have as many as
// half its pixels, each many times the size of a pixel, so what does not need
// them all together goes row by row with one buffer.
func (l layout) appendRuns(out []Run, p plane, row int) []Run {
	if p == nil {
		return out
	}
	words := l.row(p, row)
	for start := nextBit(words, 0, 0); start < l.columns; {
		end := min(nextBit(words, start, ^uint64(0)), l.columns)
		out = append(out, Run{Row: row, Start: start, End: end})
		start = nextBit(words, end, 0)
	}
	return out
}

// nextBit returns the first position from start on whose bit is set after
// flipping the words with flip, or a position beyond the last word.
func nextBit(words []uint64, start int, flip uint64) int {
	for i := start / wordBits; i < len(words); i++ {
		word := words[i] ^ flip
		if i == start/wordBits {
			word &= ^uint64(0) << (start % wordBits)
		}
		if word != 0 {
			return i*wordBits + bits.TrailingZeros64(word)
		}
	}
	return len(words) * wordBits
}

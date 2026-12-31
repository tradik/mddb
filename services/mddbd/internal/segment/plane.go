package segment

import "math/bits"

const wordBits = 64

// plane is the bitset of one slice. Every row starts at a new word and bits
// beyond the last column are zero. A nil plane is empty.
type plane []uint64

// layout is the shape of the planes of a volume.
type layout struct {
	rows, columns int
	// words is the number of words per row.
	words int
}

func (d Dims) layout() layout {
	return layout{rows: d.Rows, columns: d.Columns, words: (d.Columns + wordBits - 1) / wordBits}
}

func (l layout) newPlane() plane { return make(plane, l.rows*l.words) }

// row returns the words of one row.
func (l layout) row(p plane, row int) []uint64 {
	return p[row*l.words : (row+1)*l.words]
}

func (l layout) set(p plane, row, column int) {
	p[row*l.words+column/wordBits] |= 1 << (column % wordBits)
}

func (l layout) isSet(p plane, row, column int) bool {
	return p != nil && p[row*l.words+column/wordBits]>>(column%wordBits)&1 == 1
}

func (p plane) count() int64 {
	total := 0
	for _, word := range p {
		total += bits.OnesCount64(word)
	}
	return int64(total)
}

// orNil returns nil for a plane without a bit, so that it takes no memory.
func (p plane) orNil() plane {
	for _, word := range p {
		if word != 0 {
			return p
		}
	}
	return nil
}

// without returns the bits of p that are not in other.
func (p plane) without(other plane) plane {
	if p == nil || other == nil {
		return p
	}
	out := make(plane, len(p))
	for i, word := range p {
		out[i] = word &^ other[i]
	}
	return out.orNil()
}

// keep clears the bits of p that are not in other, which is not nil.
func (p plane) keep(other plane) {
	for i, word := range other {
		p[i] &= word
	}
}

// fillWord extends the bits of found, which lie in open, through the bits of
// open that touch them within the word.
func fillWord(found, open uint64) uint64 {
	up, down := open, open
	for shift := 1; shift < wordBits; shift *= 2 {
		found |= up & (found << shift)
		up &= up << shift
	}
	for shift := 1; shift < wordBits; shift *= 2 {
		found |= down & (found >> shift)
		down &= down >> shift
	}
	return found
}

// rowsAround returns the word at i of the rows next to it, 0 outside.
func (l layout) rowsAround(p plane, i int) (previous, next uint64) {
	if i >= l.words {
		previous = p[i-l.words]
	}
	if i+l.words < len(p) {
		next = p[i+l.words]
	}
	return previous, next
}

// columnsAround returns the word at i of p moved by one column each way.
func (l layout) columnsAround(p plane, i int) (previous, next uint64) {
	previous, next = p[i]<<1, p[i]>>1
	if i%l.words > 0 {
		previous |= p[i-1] >> (wordBits - 1)
	}
	if (i+1)%l.words > 0 {
		next |= p[i+1] << (wordBits - 1)
	}
	return previous, next
}

// interior returns those bits of the word at i of p whose 6 neighbours are all
// set; below and above are the planes of the slices next to it. Outside the
// slice nothing is set.
func (l layout) interior(below, p, above plane, i int) uint64 {
	if p[i] == 0 || below == nil || above == nil {
		return 0
	}
	up, down := l.rowsAround(p, i)
	left, right := l.columnsAround(p, i)
	return p[i] & up & down & left & right & below[i] & above[i]
}

// erode returns the voxels of p whose 6 neighbours are all set.
func (l layout) erode(below, p, above plane) plane {
	if below == nil || p == nil || above == nil {
		return nil
	}
	out := l.newPlane()
	for i := range p {
		out[i] = l.interior(below, p, above, i)
	}
	return out.orNil()
}

// dilate returns p with the 6 neighbours of all its voxels. The caller makes
// sure that no neighbour lies beyond the last column.
func (l layout) dilate(below, p, above plane) plane {
	if below == nil && p == nil && above == nil {
		return nil
	}
	out := l.newPlane()
	l.dilateInto(out, below, p, above)
	return out
}

// dilateInto replaces out by the result of dilate.
func (l layout) dilateInto(out, below, p, above plane) {
	clear(out)
	for i, word := range p {
		up, down := l.rowsAround(p, i)
		left, right := l.columnsAround(p, i)
		out[i] = word | up | down | left | right
	}
	for _, neighbour := range []plane{below, above} {
		for i, word := range neighbour {
			out[i] |= word
		}
	}
}

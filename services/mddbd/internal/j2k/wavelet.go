package j2k

// wavelet is the reversible 5/3 synthesis (Annex F.3). It keeps its buffer.
type wavelet struct{ line []int32 }

// lanes is how many columns are transformed together, to walk memory by rows.
const lanes = 16

// inverse merges the four subbands of a resolution level, which lie in the top
// left corner of the plane, into its samples. area is the level's place on its
// own grid: whether it starts odd decides which samples are high-pass ones.
func (w *wavelet) inverse(plane []int32, stride int, area rect) {
	width, height := area.width(), area.height()
	if area.empty() {
		return
	}
	if need := max(width, height*lanes); cap(w.line) < need {
		w.line = make([]int32, need)
	}
	// Rows before columns: rounding makes the order matter (figure F.6).
	line := w.line[:width]
	for y := range height {
		row := plane[y*stride:][:width]
		interleave(line, row, area.x0&1)
		copy(row, line)
		liftRow(row, area.x0&1)
	}
	for x := 0; x < width; x += lanes {
		w.inverseColumns(plane[x:], stride, min(lanes, width-x), height, area.y0&1)
	}
}

// interleave puts the low-pass half of src at the even positions and the
// high-pass half at the odd ones; first is the parity of the first position
// (Annex F.3.3).
func interleave(dst, src []int32, first int) {
	low := (len(src) + 1 - first) / 2
	for i, v := range src[:low] {
		dst[2*i+first] = v
	}
	for i, v := range src[low:] {
		dst[2*i+1-first] = v
	}
}

// liftRow undoes the two lifting steps on a row (equations F-5 and F-6). The
// signal is mirrored at its ends.
func liftRow(x []int32, first int) {
	n := len(x)
	if n == 1 {
		// Annex F.3.6: a single high-pass sample was doubled.
		x[0] >>= first
		return
	}
	for i := first; i < n; i += 2 {
		left, right := neighbours(i, n)
		x[i] -= (x[left] + x[right] + 2) >> 2
	}
	for i := 1 - first; i < n; i += 2 {
		left, right := neighbours(i, n)
		x[i] += (x[left] + x[right]) >> 1
	}
}

// neighbours returns the positions on both sides of i, mirrored at the ends of
// a signal of n samples, n being 2 at least.
func neighbours(i, n int) (left, right int) {
	left, right = i-1, i+1
	if left < 0 {
		left = 1
	}
	if right == n {
		right = n - 2
	}
	return left, right
}

// inverseColumns does for some adjacent columns what interleave and liftRow do
// for a row.
func (w *wavelet) inverseColumns(plane []int32, stride, columns, height, first int) {
	lines := w.line[:height*columns]
	at := func(i int) []int32 { return lines[i*columns:][:columns] }
	low := (height + 1 - first) / 2
	for y := range height {
		to := 2*y + first
		if y >= low {
			to = 2*(y-low) + 1 - first
		}
		copy(at(to), plane[y*stride:][:columns])
	}
	if height == 1 {
		for x, v := range lines {
			lines[x] = v >> first
		}
	}
	for i := first; i < height && height > 1; i += 2 {
		left, right := neighbours(i, height)
		a, b, dst := at(left), at(right), at(i)
		for x := range dst {
			dst[x] -= (a[x] + b[x] + 2) >> 2
		}
	}
	for i := 1 - first; i < height && height > 1; i += 2 {
		left, right := neighbours(i, height)
		a, b, dst := at(left), at(right), at(i)
		for x := range dst {
			dst[x] += (a[x] + b[x]) >> 1
		}
	}
	for y := range height {
		copy(plane[y*stride:][:columns], at(y))
	}
}

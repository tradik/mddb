package j2k

// The tests need codestreams of every kind, so they bring a small encoder. This
// file has its bit level: arithmetic coder, raw bits, packet header bits.

// mqEncoder is the arithmetic encoder of Annex C.2. out[0] is a placeholder for
// the byte before the first.
type mqEncoder struct {
	a, c  uint32
	count int
	out   []byte
}

func newMQEncoder() *mqEncoder { return &mqEncoder{a: 0x8000, count: 12, out: []byte{0}} }

func (e *mqEncoder) encode(context *mqState, bit uint32) {
	entry := &mqTable[*context]
	e.a -= entry.qe
	if bit == uint32(*context&1) {
		if e.a&0x8000 != 0 {
			e.c += entry.qe
			return
		}
		if e.a < entry.qe {
			e.a = entry.qe
		} else {
			e.c += entry.qe
		}
		*context = entry.afterMPS
	} else {
		if e.a < entry.qe {
			e.c += entry.qe
		} else {
			e.a = entry.qe
		}
		*context = entry.afterLPS
	}
	for {
		e.a <<= 1
		e.c <<= 1
		if e.count--; e.count == 0 {
			e.byteOut()
		}
		if e.a&0x8000 != 0 {
			return
		}
	}
}

func (e *mqEncoder) byteOut() {
	last := &e.out[len(e.out)-1]
	if *last != 0xFF && e.c >= 1<<27 {
		*last++ // the carry
		e.c &= 1<<27 - 1
	}
	if *last == 0xFF {
		e.out = append(e.out, byte(e.c>>20)) // #nosec G115 -- small numbers of a test image
		e.c &= 1<<20 - 1
		e.count = 7
		return
	}
	e.out = append(e.out, byte(e.c>>19)) // #nosec G115 -- small numbers of a test image
	e.c &= 1<<19 - 1
	e.count = 8
}

// flush ends the codeword segment and returns it.
func (e *mqEncoder) flush() []byte {
	limit := e.c + e.a
	e.c |= 0xFFFF
	if e.c >= limit {
		e.c -= 0x8000
	}
	for range 2 {
		e.c <<= e.count
		e.byteOut()
	}
	if n := len(e.out) - 1; e.out[n] == 0xFF {
		e.out = e.out[:n]
	}
	return e.out[1:]
}

// bitWriter writes bits with a zero stuffed after a byte of 0xFF.
type bitWriter struct {
	out  []byte
	left int
}

func (w *bitWriter) bit(b int) {
	if w.left == 0 {
		w.left = 8
		if n := len(w.out); n > 0 && w.out[n-1] == 0xFF {
			w.left = 7
		}
		w.out = append(w.out, 0)
	}
	w.left--
	w.out[len(w.out)-1] |= byte(b << w.left) // #nosec G115 -- small numbers of a test image
}

func (w *bitWriter) bits(v, n int) {
	for i := n - 1; i >= 0; i-- {
		w.bit(v >> i & 1)
	}
}

// finish pads a packet header.
func (w *bitWriter) finish() []byte {
	if n := len(w.out); w.out[n-1] == 0xFF {
		w.out = append(w.out, 0)
	}
	return w.out
}

// tagEncoder writes the numbers of a tag tree.
type tagEncoder struct {
	tree   tagTree
	values [][]int32
}

func newTagEncoder(columns, rows int, leaves []int32) *tagEncoder {
	t := &tagEncoder{tree: newTagTree(columns, rows)}
	for i, level := range t.tree.levels {
		values := leaves
		if i > 0 {
			below := t.tree.levels[i-1]
			values = make([]int32, len(level.nodes))
			for k := range values {
				values[k] = 1 << 30
			}
			for k, v := range t.values[i-1] {
				parent := &values[k/below.columns/2*level.columns+k%below.columns/2]
				*parent = min(*parent, v)
			}
		}
		t.values = append(t.values, values)
	}
	return t
}

// below writes whether the leaf is less than the limit.
func (t *tagEncoder) below(w *bitWriter, column, row int, limit int32) {
	low := int32(0)
	for i := len(t.tree.levels) - 1; i >= 0; i-- {
		at := row>>i*t.tree.levels[i].columns + column>>i
		node, value := &t.tree.levels[i].nodes[at], t.values[i][at]
		node.low = max(node.low, low)
		for !node.final && node.low < limit {
			if node.final = node.low == value; node.final {
				w.bit(1)
			} else {
				w.bit(0)
				node.low++
			}
		}
		low = node.low
	}
}

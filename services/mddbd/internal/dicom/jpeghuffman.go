package dicom

const (
	huffmanMaxLength = 16
	// huffmanFast is the code length up to which one lookup is enough.
	huffmanFast = 8
	// maxCategory is the last category of T.81 table H.2.
	maxCategory = 16
)

// huffmanSpec is a table as the file has it: the number of codes of each length
// from 1 to 16, and the symbols in the order of their codes.
type huffmanSpec struct {
	counts, symbols []byte
}

// huffmanTable decodes a prefix code (T.81 annex C and section F.2.2.3).
type huffmanTable struct {
	// fast maps the next 8 bits to length<<8 | symbol, 0 for longer codes.
	fast [1 << huffmanFast]uint16
	// limit is one past the last code of a length, left-aligned to 16 bits;
	// skew added to a code of that length gives the index of its symbol.
	limit, skew [huffmanMaxLength + 1]int
	symbols     []byte
}

// build derives the codes (T.81 section C.2). It refuses a table that is
// missing, has more codes than fit, or names a category that does not exist.
func (s huffmanSpec) build() (*huffmanTable, error) {
	if len(s.symbols) == 0 {
		return nil, errJPEG
	}
	for _, category := range s.symbols {
		if category > maxCategory {
			return nil, errJPEG
		}
	}
	t := &huffmanTable{symbols: s.symbols}
	code, index := 0, 0
	for i, n := range s.counts {
		length, count := i+1, int(n)
		code <<= 1
		if code+count > 1<<length {
			return nil, errJPEG
		}
		t.skew[length] = index - code
		if length <= huffmanFast {
			t.fill(code, length, s.symbols[index:index+count])
		}
		code += count
		index += count
		t.limit[length] = code << (huffmanMaxLength - length)
	}
	return t, nil
}

// fill enters consecutive codes of one length into the fast lookup.
func (t *huffmanTable) fill(code, length int, symbols []byte) {
	spread := 1 << (huffmanFast - length)
	for i, symbol := range symbols {
		from := (code + i) * spread
		for at := from; at < from+spread; at++ {
			t.fast[at] = uint16(length&0xFF)<<8 | uint16(symbol)
		}
	}
}

// lookup finds the code at the start of 16 bits; length 0 means there is none.
func (t *huffmanTable) lookup(window int) (symbol, length int) {
	if e := t.fast[window>>(huffmanMaxLength-huffmanFast)]; e != 0 {
		return int(e & 0xFF), int(e >> 8)
	}
	for length = huffmanFast + 1; length <= huffmanMaxLength; length++ {
		if window < t.limit[length] {
			return int(t.symbols[window>>(huffmanMaxLength-length)+t.skew[length]]), length
		}
	}
	return 0, 0
}

// jpegBits reads entropy-coded data, most significant bit first. It never
// passes a marker (T.81 section F.2.2.5).
type jpegBits struct {
	data []byte
	// held keeps the next count bits in its low end.
	held  uint64
	count int
}

// fill loads whole bytes. A zero stuffed after 0xFF is dropped.
func (b *jpegBits) fill() {
	for b.count <= 56 && len(b.data) > 0 {
		next, size := b.data[0], 1
		if next == 0xFF {
			if len(b.data) < 2 || b.data[1] != 0 {
				return
			}
			size = 2
		}
		b.data = b.data[size:]
		b.held = b.held<<8 | uint64(next)
		b.count += 8
	}
}

// difference decodes one prediction error (T.81 section H.1.2.2): a category,
// then as many extra bits, where the lower half of the range is negative.
// Category 16 is the value 32768 alone and has no extra bits.
func (b *jpegBits) difference(t *huffmanTable) (int, error) {
	if b.count < 2*huffmanMaxLength {
		b.fill()
	}
	var window int
	if b.count >= huffmanMaxLength {
		window = int(b.held >> (b.count - huffmanMaxLength) & 0xFFFF)
	} else {
		window = int(b.held << (huffmanMaxLength - b.count) & 0xFFFF)
	}
	category, length := t.lookup(window)
	extra := category % maxCategory
	if length == 0 || length+extra > b.count {
		return 0, errJPEG
	}
	b.count -= length + extra
	if category == maxCategory {
		return 1 << 15, nil
	}
	value := int(b.held>>b.count&0xFFFF) & (1<<extra - 1)
	if value < 1<<extra>>1 {
		value -= 1<<extra - 1
	}
	return value, nil
}

// restart drops the padding of the last byte and steps over the restart marker,
// which has to be the given one.
func (b *jpegBits) restart(number int) error {
	b.fill()
	for len(b.data) > 2 && b.data[1] == 0xFF {
		b.data = b.data[1:] // fill bytes before the marker
	}
	if b.count >= 8 || len(b.data) < 2 || int(b.data[1]) != jpegRST0+number%8 {
		return errJPEG
	}
	b.data = b.data[2:]
	b.count = 0
	return nil
}

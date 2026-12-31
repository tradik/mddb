package j2k

// bitReader reads the bits of a packet header. After a byte of 0xFF the next
// one holds seven bits, the highest being stuffed (Annex B.10.1).
type bitReader struct {
	data []byte
	pos  int
	left int // unread bits of the byte before pos
}

func (r *bitReader) bit() (int, error) {
	if r.left == 0 {
		if r.pos >= len(r.data) {
			return 0, errTruncated
		}
		r.left = 8
		if r.pos > 0 && r.data[r.pos-1] == 0xFF {
			r.left = 7
		}
		r.pos++
	}
	r.left--
	return int(r.data[r.pos-1]>>r.left) & 1, nil
}

// bits reads a number of n bits.
func (r *bitReader) bits(n int) (int, error) {
	v := 0
	for range n {
		b, err := r.bit()
		if err != nil {
			return 0, err
		}
		v = v<<1 | b
	}
	return v, nil
}

// finish returns the position after the header: a last byte of 0xFF is
// followed by a stuffed one.
func (r *bitReader) finish() (int, error) {
	if r.pos > 0 && r.data[r.pos-1] == 0xFF {
		if r.pos++; r.pos > len(r.data) {
			return 0, errTruncated
		}
	}
	return r.pos, nil
}

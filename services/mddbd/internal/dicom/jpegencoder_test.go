package dicom

import (
	"encoding/binary"
	"math/bits"
)

// This file is a small lossless JPEG encoder (ITU-T T.81 annex H).

// jpegImage is what to encode; zero fields are left out of the stream.
type jpegImage struct {
	rows, columns, precision int
	predictor, transform     int
	restartRows              int
	samples                  []int
}

// jpegCounts gives the 17 categories codes of 2 to 15 bits, category 0 the
// shortest.
var jpegCounts = []byte{0, 1, 2, 3, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0}

func jpegSegmentOf(marker int, body ...byte) []byte {
	out := []byte{0xFF, byte(marker & 0xFF)}
	return append(binary.BigEndian.AppendUint16(out, u16(len(body)+2)), body...)
}

func jpegTable(id byte) []byte {
	body := append([]byte{id}, jpegCounts...)
	for category := range byte(17) {
		body = append(body, category)
	}
	return jpegSegmentOf(jpegDHT, body...)
}

// head is everything between SOI and the entropy-coded data.
func (j jpegImage) head() (frame, scan []byte) {
	size := binary.BigEndian.AppendUint16(nil, u16(j.rows))
	size = binary.BigEndian.AppendUint16(size, u16(j.columns))
	frame = jpegSegmentOf(jpegSOF3, append(append([]byte{byte(j.precision & 0xFF)}, size...), 1, 1, 0x11, 0)...)
	scan = jpegSegmentOf(jpegSOS, 1, 1, 0x10, byte(j.predictor&0xFF), 0, byte(j.transform&0xFF))
	return frame, scan
}

func (j jpegImage) encode() []byte {
	frame, scan := j.head()
	out := append([]byte{0xFF, jpegSOI}, jpegSegmentOf(0xFE, []byte("comment")...)...)
	out = append(out, frame...)
	out = append(append(out, jpegTable(0)...), jpegTable(1)...)
	if j.restartRows > 0 {
		out = append(out, jpegSegmentOf(jpegDRI, binary.BigEndian.AppendUint16(nil, u16(j.restartRows*j.columns))...)...)
	}
	out = append(out, scan...)
	out = append(append(out, j.entropy()...), 0xFF, jpegEOI)
	return append(out, make([]byte, len(out)%2)...)
}

func (j jpegImage) entropy() []byte {
	var w jpegWriter
	at := func(row, column int) int { return j.samples[row*j.columns+column] >> j.transform }
	for row := range j.rows {
		top := row == 0
		if j.restartRows > 0 && row > 0 && row%j.restartRows == 0 {
			w.flush()
			w.out = append(w.out, 0xFF, byte((jpegRST0+(row/j.restartRows-1)%8)&0xFF))
			top = true
		}
		for column := range j.columns {
			var p int
			switch {
			case top && column == 0:
				p = 1 << (j.precision - j.transform - 1)
			case top:
				p = at(row, column-1)
			case column == 0:
				p = at(row-1, 0)
			default:
				a, b, c := at(row, column-1), at(row-1, column), at(row-1, column-1)
				p = []int{0, a, b, c, a + b - c, a + (b-c)>>1, b + (a-c)>>1, (a + b) / 2}[j.predictor]
			}
			w.difference(at(row, column) - p)
		}
	}
	w.flush()
	return w.out
}

// jpegWriter packs codes into bytes, high bits first, and stuffs zeros.
type jpegWriter struct {
	out   []byte
	held  uint64
	count int
}

func (w *jpegWriter) put(value, length int) {
	w.held = w.held<<length | uint64(u16(value))
	for w.count += length; w.count >= 8; w.count -= 8 {
		b := byte(w.held >> (w.count - 8) & 0xFF)
		if w.out = append(w.out, b); b == 0xFF {
			w.out = append(w.out, 0)
		}
	}
}

// flush fills the last byte with ones.
func (w *jpegWriter) flush() {
	if w.count > 0 {
		w.put(1<<(8-w.count)-1, 8-w.count)
	}
}

func (w *jpegWriter) difference(d int) {
	d &= 0xFFFF
	if d > 1<<15 {
		d -= 1 << 16
	}
	category := bits.Len(uint(max(d, -d)))
	code, index := 0, 0
	for i, n := range jpegCounts {
		code <<= 1
		if category < index+int(n) {
			w.put(code+category-index, i+1)
			break
		}
		code += int(n)
		index += int(n)
	}
	if category == 16 {
		return
	}
	if d < 0 {
		d += 1<<category - 1
	}
	w.put(d, category)
}

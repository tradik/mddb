package j2k

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"testing"
)

// The test sequence of the arithmetic coder, which JPEG 2000 shares with JBIG2
// (ITU-T T.88 annex H.2).
var (
	mqPlain = []byte{
		0x00, 0x02, 0x00, 0x51, 0x00, 0x00, 0x00, 0xC0, 0x03, 0x52, 0x87, 0x2A, 0xAA, 0xAA, 0xAA, 0xAA,
		0x82, 0xC0, 0x20, 0x00, 0xFC, 0xD7, 0x9E, 0xF6, 0xBF, 0x7F, 0xED, 0x90, 0x4F, 0x46, 0xA3, 0xBF,
	}
	mqCoded = []byte{
		0x84, 0xC7, 0x3B, 0xFC, 0xE1, 0xA1, 0x43, 0x04, 0x02, 0x20, 0x00, 0x00, 0x41, 0x0D, 0xBB, 0x86,
		0xF4, 0x31, 0x7F, 0xFF, 0x88, 0xFF, 0x37, 0x47, 0x1A, 0xDB, 0x6A, 0xDF, 0xFF, 0xAC,
	}
)

func TestArithmeticCoder(t *testing.T) {
	var d mqDecoder
	d.init(mqCoded)
	e := newMQEncoder()
	var reading, writing mqState
	for i, want := range mqPlain {
		got := byte(0)
		for range 8 {
			got = got<<1 | byte(d.decode(&reading)) // #nosec G115 -- small numbers of a test image
		}
		if got != want {
			t.Fatalf("byte %d is %02X, want %02X", i, got, want)
		}
		for b := 7; b >= 0; b-- {
			e.encode(&writing, uint32(want>>b&1))
		}
	}
	// The sequence ends with a marker that is not part of the segment.
	if got := e.flush(); !bytes.Equal(got, mqCoded[:len(mqCoded)-2]) {
		t.Errorf("encoded % X", got)
	}
}

func TestTagTree(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4)) // #nosec G404 -- reproducible test data
	for _, size := range [][2]int{{1, 1}, {6, 3}, {1, 9}, {8, 8}, {13, 2}} {
		columns, rows := size[0], size[1]
		values := make([]int32, columns*rows)
		for i := range values {
			values[i] = r.Int32N(6)
		}
		w := &bitWriter{}
		coded := newTagEncoder(columns, rows, values)
		for limit := range int32(7) {
			for i := range values {
				coded.below(w, i%columns, i/columns, limit)
			}
		}
		bits, tree := &bitReader{data: w.finish()}, newTagTree(columns, rows)
		for limit := range int32(7) {
			for i, v := range values {
				got, err := tree.below(bits, i%columns, i/columns, limit)
				if err != nil || got != (v < limit) {
					t.Fatalf("%dx%d leaf %d limit %d: %v, %v", columns, rows, i, limit, got, err)
				}
			}
		}
	}
}

func TestPassCount(t *testing.T) {
	for n := 1; n <= maxPasses; n++ {
		w := &bitWriter{}
		writePassCount(w, n)
		if got, err := passCount(&bitReader{data: w.finish()}); err != nil || got != n {
			t.Fatalf("%d passes read as %d, %v", n, got, err)
		}
	}
}

// A header whose last byte is 0xFF is followed by a stuffed byte.
func TestHeaderEnd(t *testing.T) {
	r := &bitReader{data: []byte{0xFF, 0x00}}
	if _, err := r.bits(8); err != nil {
		t.Fatal(err)
	}
	if pos, err := r.finish(); pos != 2 || err != nil {
		t.Errorf("ended at %d, %v", pos, err)
	}
	r = &bitReader{data: []byte{0xFF}, pos: 1}
	if _, err := r.finish(); err == nil {
		t.Error("the stuffed byte is missing")
	}
}

// withPackets returns a stream of a 1x1 image with the given packet data.
func withPackets(levels int, packets ...byte) ([]byte, Format) {
	p := newPicture(1, 1, 12, false)
	p.levels = levels
	data := p.encode()
	data = data[:bytes.Index(data, be16(markerSOD))+2]
	sot := bytes.Index(data, be16(markerSOT))
	copy(data[sot+6:], be32(len(data)-sot+len(packets)))
	return append(append(data, packets...), be16(markerEOC)...), p.Format
}

func TestBrokenPacketHeader(t *testing.T) {
	for name, c := range map[string]struct {
		levels  int
		packets []byte
	}{
		// Bits: packet, inclusion, no missing plane, one pass, then the length.
		"length without end": {0, []byte{0b1110_1111, 0xFF}},
		"length of 33 bits":  {0, []byte{0b1110_1111, 0xFF, 0x7F, 0xFF, 0x7F, 0xF0}},
		"missing planes":     {0, []byte{0b1100_0000, 0, 0, 0}},
		// The upper level of a single pixel has no code-blocks.
		"no stuffed byte": {1, []byte{0, 0xFF}},
	} {
		data, format := withPackets(c.levels, c.packets...)
		if _, err := Decode(data, format); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	data, format := withPackets(1, 0, 0)
	if got, err := Decode(data, format); err != nil || got[0] != 1<<11 {
		t.Errorf("empty packets: %v, %v", got, err)
	}
}

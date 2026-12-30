package volume

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func bandSamples(rows, cols int) map[string][]uint16 {
	alternating := func(row, col int) uint16 {
		if (row+col)%2 == 0 {
			return 0
		}
		return 65535
	}
	return map[string][]uint16{
		"random":      randomBand(rows, cols),
		"zero":        make([]uint16, rows*cols),
		"highest":     fill(rows, cols, func(int, int) uint16 { return 65535 }),
		"alternating": fill(rows, cols, alternating),
		"gradient":    fill(rows, cols, func(row, col int) uint16 { return uint16((3*row + col) & 0xffff) }), // #nosec G115 -- masked to 16 bits
		"ct":          ctLike(rows, cols, 15, true),
	}
}

func TestBandRoundTrip(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {1, 7}, {7, 1}, {42, 3000}, {174, 3000}, {512, 512}, {1024, 512}} {
		rows, cols := size[0], size[1]
		for name, want := range bandSamples(rows, cols) {
			input := slices.Clone(want)
			chunk, err := EncodeBand(input, cols)
			if err != nil {
				t.Fatalf("%s %v: %v", name, size, err)
			}
			got, err := DecodeBand(chunk, cols, rows)
			if err != nil {
				t.Fatalf("%s %v: %v", name, size, err)
			}
			if !slices.Equal(got, want) || !slices.Equal(input, want) {
				t.Errorf("%s %v: values changed", name, size)
			}
		}
	}
}

func TestBandLayout(t *testing.T) {
	chunk, err := EncodeBand([]uint16{1, 65535, 300, 0, 0, 65535}, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{'M', 'V', 'O', 'L', 1, 1, 0, 0, 3, 0, 0, 0, 2, 0, 0, 0}
	if !bytes.Equal(chunk[:16], want) {
		t.Errorf("header %v", chunk[:16])
	}
	filtered, err := sharedDecoder().DecodeAll(chunk[BandHeaderBytes:], make([]byte, 0, 12))
	if err != nil || !bytes.Equal(filtered, []byte{
		// Differences 1, -1, 300 and then -1, 1, -301, zigzag-mapped to
		// 2, 1, 600 and 1, 2, 601.
		2, 1, 0x58, 1, 2, 0x59,
		0, 0, 2, 0, 0, 2,
	}) {
		t.Errorf("filtered values %v, %v", filtered, err)
	}
}

// Every difference two values can have must survive, including the extremes.
func TestFilterIsReversibleForEveryDifference(t *testing.T) {
	const cols = 1 << 16
	values := fill(3, cols, func(row, col int) uint16 {
		return [3]uint16{0x8000, uint16(col & 0xffff), 0x7fff}[row] // #nosec G115 -- masked to 16 bits
	})
	filtered := make([]byte, len(values)*bytesPerValue)
	filter(filtered, values, cols)
	got := make([]uint16, len(values))
	unfilter(got, filtered, cols)
	if !slices.Equal(got, values) {
		t.Error("values changed")
	}
}

func TestDecodeRefusesAlteredValues(t *testing.T) {
	filtered := make([]byte, 128)
	chunk := smallChunk(t)
	filter(filtered, ctLike(8, 8, 5, false), 8)
	for i := range filtered {
		filtered[i] ^= 1
		altered := sharedEncoder().EncodeAll(filtered, bytes.Clone(chunk[:BandHeaderBytes]))
		if _, err := DecodeBand(altered, 8, 8); !errors.Is(err, ErrCorruptBand) {
			t.Errorf("byte %d: %v", i, err)
		}
		filtered[i] ^= 1
	}
}

func TestBandRefusesWrongSizes(t *testing.T) {
	for _, tc := range []struct{ values, cols int }{{0, 5}, {5, 0}, {5, -1}, {5, 2}, {MaxBandBytes/2 + 512, 512}} {
		if _, err := EncodeBand(make([]uint16, tc.values), tc.cols); !errors.Is(err, ErrInvalidSize) {
			t.Errorf("EncodeBand(%d values, %d cols): %v", tc.values, tc.cols, err)
		}
	}
	if _, err := DecodeBand(nil, MaxDimension, MaxDimension); !errors.Is(err, ErrInvalidSize) {
		t.Errorf("oversized DecodeBand: %v", err)
	}
	if err := DecodeBandInto(make([]uint16, 5), nil, 2); !errors.Is(err, ErrInvalidSize) {
		t.Errorf("partial row in DecodeBandInto: %v", err)
	}
}

func smallChunk(t testing.TB) []byte {
	t.Helper()
	chunk, err := EncodeBand(ctLike(8, 8, 5, false), 8)
	if err != nil {
		t.Fatal(err)
	}
	return chunk
}

func TestDecodeRefusesEveryTruncation(t *testing.T) {
	chunk := smallChunk(t)
	for length := range chunk {
		if _, err := DecodeBand(chunk[:length], 8, 8); !errors.Is(err, ErrCorruptBand) {
			t.Fatalf("%d of %d bytes: %v", length, len(chunk), err)
		}
	}
}

func TestDecodeRefusesAlteredHeader(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset int
		want   error
	}{
		{"magic", 0, ErrCorruptBand},
		{"version", 4, ErrUnsupportedVersion},
		{"codec", 5, ErrUnsupportedVersion},
		{"reserved", 7, ErrCorruptBand},
		{"cols", 8, ErrBandMismatch},
		{"cols, highest byte", 11, ErrBandMismatch},
		{"rows", 12, ErrBandMismatch},
		{"checksum", 16, ErrCorruptBand},
	} {
		chunk := smallChunk(t)
		chunk[tc.offset] ^= 0x80
		if _, err := DecodeBand(chunk, 8, 8); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// The same number of values in another shape is another band.
	if _, err := DecodeBand(smallChunk(t), 16, 4); !errors.Is(err, ErrBandMismatch) {
		t.Errorf("other shape: %v", err)
	}
}

func TestDecodeBoundsTheOutput(t *testing.T) {
	chunk := smallChunk(t)
	withPayload := func(size int, options ...zstd.EOption) []byte {
		encoder := must(zstd.NewWriter(nil, options...))
		return encoder.EncodeAll(make([]byte, size), bytes.Clone(chunk[:BandHeaderBytes]))
	}
	var stream bytes.Buffer // a stream does not declare its size in advance
	writer := must(zstd.NewWriter(&stream))
	for range 64 {
		must(writer.Write(make([]byte, MaxBandBytes)))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for name, hostile := range map[string][]byte{
		"declared 64 MiB":   withPayload(64 * MaxBandBytes),
		"undeclared 64 MiB": append(bytes.Clone(chunk[:BandHeaderBytes]), stream.Bytes()...),
		"one value more":    withPayload(130),
		"one value fewer":   withPayload(126),
		"second frame":      append(bytes.Clone(chunk), chunk[BandHeaderBytes:]...),
		"trailing bytes":    append(bytes.Clone(chunk), 1, 2, 3, 4, 5, 6, 7, 8),
	} {
		if _, err := DecodeBand(hostile, 8, 8); !errors.Is(err, ErrCorruptBand) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestBandsConcurrently(t *testing.T) {
	var group sync.WaitGroup
	for worker := range 16 {
		group.Go(func() {
			rows := 20 + worker
			want := ctLike(rows, 64, float64(worker), false)
			for range 20 {
				chunk, err := EncodeBand(want, 64)
				if err != nil {
					t.Error(err)
					return
				}
				got, err := DecodeBand(chunk, 64, rows)
				if err != nil || !slices.Equal(got, want) {
					t.Errorf("worker %d: values changed, %v", worker, err)
				}
			}
		})
	}
	group.Wait()
}

func TestMustPanicsOnError(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	must(0, errors.New("wrong option"))
}

func FuzzDecodeBand(f *testing.F) {
	chunk := smallChunk(f)
	f.Add(chunk, uint16(8), uint16(8))
	f.Add(chunk[:30], uint16(8), uint16(8))
	f.Add(chunk[BandHeaderBytes:], uint16(1), uint16(1))
	f.Add([]byte(bandMagic), uint16(65535), uint16(65535))
	f.Fuzz(func(t *testing.T, data []byte, cols, rows uint16) {
		// The second run repairs the header, so that the fuzzer also reaches
		// the decompressor.
		repaired := bytes.Clone(data)
		if len(repaired) >= BandHeaderBytes {
			copy(repaired, chunk[:8])
			binary.LittleEndian.PutUint32(repaired[8:], uint32(cols))
			binary.LittleEndian.PutUint32(repaired[12:], uint32(rows))
		}
		for _, input := range [][]byte{data, repaired} {
			values, err := DecodeBand(input, int(cols), int(rows))
			if err != nil {
				continue
			}
			again, err := EncodeBand(values, int(cols))
			if err != nil {
				t.Fatal(err)
			}
			second, err := DecodeBand(again, int(cols), int(rows))
			if err != nil || !slices.Equal(values, second) {
				t.Fatalf("an accepted band does not survive: %v", err)
			}
		}
	})
}

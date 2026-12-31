package dicom

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

// threeFrames is a multi-frame file whose pixel data is put together by split
// from the streams of its frames, and the values it holds.
func threeFrames(split func(streams [][]byte) fragments) (file []byte, want []int) {
	j := jpegImage{rows: 6, columns: 5, precision: 12, predictor: 1}
	var streams [][]byte
	for i := range 3 {
		j.samples = make([]int, j.rows*j.columns)
		for at := range j.samples {
			j.samples[at] = 1000*i + at*at
		}
		streams = append(streams, j.encode())
		want = append(want, j.samples...)
	}
	d := j.picture(false).fields(identified("CT").with(0x00280008, "IS", "3"), split(streams))
	return d.file(uidJPEGFirst), want
}

// halves cuts every stream in two; the table gives the start of each frame.
func halves(streams [][]byte) (table []byte, parts fragments) {
	at := 0
	for _, s := range streams {
		table = append32(table, explicitLE, at)
		half := len(s) / 4 * 2
		parts = append(parts, s[:half], s[half:])
		at += len(s) + 16
	}
	return table, parts
}

func TestFragmentsOfFrames(t *testing.T) {
	cases := map[string]func(streams [][]byte) fragments{
		"one each, no table": func(s [][]byte) fragments { return append(fragments{{}}, s...) },
		"split, with table": func(s [][]byte) fragments {
			table, parts := halves(s)
			return append(fragments{table}, parts...)
		},
		"split, no table": func(s [][]byte) fragments {
			_, parts := halves(s)
			return append(fragments{{}}, parts...)
		},
		"split, wrong table": func(s [][]byte) fragments {
			table, parts := halves(s)
			table[4] += 2
			return append(fragments{table}, parts...)
		},
		"split, table past the end": func(s [][]byte) fragments {
			table, parts := halves(s)
			table[11] = 0x7F
			return append(fragments{table}, parts...)
		},
	}
	for name, split := range cases {
		t.Run(name, func(t *testing.T) {
			file, want := threeFrames(split)
			checkSlice(t, "values", allValues(t, mustParse(t, file, loadPixels)), want...)
		})
	}
}

func TestOneFrameInManyFragments(t *testing.T) {
	j := jpegImage{rows: 6, columns: 5, precision: 12, predictor: 1}.noisy()
	parts := fragments{{}}
	for part := range slices.Chunk(j.encode(), 10) {
		parts = append(parts, part)
	}
	d := j.picture(false).fields(identified("CT"), parts)
	checkSlice(t, "values", allValues(t, mustParse(t, d.file(uidJPEGFirst), loadPixels)), j.samples...)
}

func TestFragmentsThatDoNotMatch(t *testing.T) {
	cases := map[string]func(streams [][]byte) fragments{
		"none":            func([][]byte) fragments { return fragments{{}} },
		"too few":         func(s [][]byte) fragments { return fragments{{}, s[0], s[1]} },
		"too many":        func(s [][]byte) fragments { return append(fragments{{}}, append(s, s...)...) },
		"stray at start":  func(s [][]byte) fragments { return append(fragments{{}, {0, 0}}, s...) },
		"beyond counting": func([][]byte) fragments { return make(fragments, maxExtraFragments+6) },
	}
	for name, split := range cases {
		t.Run(name, func(t *testing.T) {
			file, _ := threeFrames(split)
			in := mustParse(t, file, loadPixels)
			check(t, "frames", in.Frames(), 0)
			check(t, "refused", errors.Is(in.PixelError(), ErrPixelData), true)
		})
	}
}

func TestTruncatedFragments(t *testing.T) {
	file, _ := threeFrames(func(s [][]byte) fragments {
		table, parts := halves(s)
		return append(fragments{table}, parts...)
	})
	start := bytes.Index(file, []byte("\xE0\x7F\x10\x00OW"))
	for n := start + 1; n < len(file); n++ {
		if err := parseError(t, file[:n], loadPixels); !errors.Is(err, ErrMalformed) {
			t.Fatalf("cut at %d: %v", n, err)
		}
	}
}

package j2k

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goldenFormat and goldenSamples describe the image in testdata, a formula and
// no scan. The streams were written by OpenJPEG 2.5.4, so they test this package
// against another reading of the standard than its own.
func goldenFormat(file string) Format {
	if strings.Contains(file, "-8.") {
		return Format{Width: 43, Height: 31, Precision: 8}
	}
	return Format{Width: 43, Height: 31, Precision: 16}
}

func goldenSamples(f Format) []uint16 {
	out := make([]uint16, 0, f.Width*f.Height)
	for y := range f.Height {
		for x := range f.Width {
			v := x*200 + y*y*9 + (x*7919+y*104729)*31%61
			if f.Precision == 8 {
				v = v >> 7 & 0xFF
			}
			out = append(out, uint16(v))
		}
	}
	return out
}

func goldenFiles(t testing.TB) map[string][]byte {
	t.Helper()
	names, err := filepath.Glob("testdata/*.j*")
	if err != nil || len(names) != 10 {
		t.Fatalf("found %d files, %v", len(names), err)
	}
	out := map[string][]byte{}
	for _, name := range names {
		data, err := os.ReadFile(name) // #nosec G304 -- names from testdata
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(name)] = data
	}
	return out
}

func TestForeignEncoder(t *testing.T) {
	for name, data := range goldenFiles(t) {
		t.Run(name, func(t *testing.T) {
			f := goldenFormat(name)
			got, err := Decode(data, f)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, goldenSamples(f)) {
				t.Error("the decoded samples differ")
			}
		})
	}
}

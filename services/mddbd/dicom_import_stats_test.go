package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// impContext runs a function once, when it is asked whether it has ended.
type impContext struct {
	context.Context
	once func()
}

func (c *impContext) Err() error {
	if f := c.once; f != nil {
		c.once = nil
		f()
	}
	return c.Context.Err()
}

// When another import ends while the statistics are computed, they are left
// to it.
func TestDicomImportStatisticsOvertaken(t *testing.T) {
	s := impServer(t)
	w, err := s.newVolumeWriter("docs", "id", volumeHeader(2, 2))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.writeSlice(volumeSliceAt(0), volumeValues(2, 2, 0)); err != nil {
		t.Fatal(err)
	}
	ctx := &impContext{t.Context(), func() { storeVolume(t, s, "docs", "id", 2, 2, 1) }}
	if m, err := (&dicomSeriesImport{}).finishPixels(ctx, w); err != nil || m.Statistics == nil {
		t.Errorf("%v %+v", err, m.Statistics)
	}
	assertVolume(t, s, "docs", "id", 2, 2, 0, 1)
	if r, err := s.openVolume("docs", "id"); err != nil || r.manifest.Statistics != nil {
		t.Errorf("statistics of other slices were stored: %v", err)
	}
}

// Statistics of slices that are all padding do not exist, and a missing chunk
// or a cancelled request is an error.
func TestDicomVolumeStatistics(t *testing.T) {
	s := impServer(t)
	header := volumeHeader(1, 2)
	header.PaddingValue = new(7)
	w, err := s.newVolumeWriter("docs", "id", header)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.writeSlice(volumeSliceAt(0), []uint16{7, 7}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
	r, err := s.openVolume("docs", "id")
	if err != nil {
		t.Fatal(err)
	}
	if st, err := dicomVolumeStatistics(t.Context(), r); st != nil || err != nil {
		t.Errorf("%+v %v", st, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := dicomVolumeStatistics(ctx, r); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	s.deleteVolume("docs", "id")
	if _, err := dicomVolumeStatistics(t.Context(), r); !errors.Is(err, errVolumeIncomplete) {
		t.Error(err)
	}
	if _, err := (&dicomSeries{}).summarizeAll(t.Context(), &dicomBins{}); !errors.Is(err, dicom.ErrInvalidOption) {
		t.Error(err)
	}
}

// impStatistics stores one slice and returns its statistics.
func impStatistics(t *testing.T, s *Server, slope float64, values ...uint16) *volume.Statistics {
	t.Helper()
	id := t.Name()
	w, err := s.newVolumeWriter("docs", id, volumeHeader(1, len(values)))
	if err != nil {
		t.Fatal(err)
	}
	slice := volumeSliceAt(0)
	slice.RescaleSlope = slope
	if err := w.writeSlice(slice, values); err != nil {
		t.Fatal(err)
	}
	if _, err := w.finish(); err != nil {
		t.Fatal(err)
	}
	r, err := s.openVolume("docs", id)
	if err != nil {
		t.Fatal(err)
	}
	st, err := dicomVolumeStatistics(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	r.manifest.Statistics = st
	if err := s.putVolumeStatistics("docs", id, r.manifest); err != nil {
		t.Fatal(err)
	}
	return st
}

// impBelow counts the values under a bound, which must be the edge of a bin.
func impBelow(t *testing.T, h *volume.Histogram, bound float64) (n int64) {
	t.Helper()
	edge := (bound - h.Low) / h.BinWidth
	if edge != math.Trunc(edge) || edge < 0 || int(edge) > len(h.Counts) {
		t.Fatalf("%v is not an edge: bins of %v from %v", bound, h.BinWidth, h.Low)
	}
	for _, c := range h.Counts[:int(edge)] {
		n += c
	}
	return n
}

// The stored histogram is exact: the usual interval bounds are edges of its
// bins, so an interval can be counted without the pixels.
func TestDicomStoredHistogram(t *testing.T) {
	s := impServer(t)
	t.Run("the whole range of CT", func(t *testing.T) {
		h := impStatistics(t, s, 1, 0, 523, 524, 873, 874, 1123, 1124, 4095).Histogram
		if h.Low != -1024 || h.BinWidth != 1 || len(h.Counts) != 4096 {
			t.Errorf("%d bins of %v from %v", len(h.Counts), h.BinWidth, h.Low)
		}
		for bound, want := range map[float64]int64{-500: 2, -150: 4, 100: 6} {
			if n := impBelow(t, h, bound); n != want {
				t.Errorf("%d values below %v, want %d", n, bound, want)
			}
		}
	})
	t.Run("a wider range", func(t *testing.T) {
		h := impStatistics(t, s, 1, 0, 523, 524, 5000).Histogram
		if h.BinWidth != 2 || impBelow(t, h, -500) != 2 || impBelow(t, h, 100) != 3 {
			t.Errorf("%+v", h)
		}
	})
	t.Run("steps of two units", func(t *testing.T) {
		// The slices could hold more values than there are fine bins.
		h := impStatistics(t, s, 2, 0, 261, 262, 2047).Histogram
		if h.BinWidth != 1 || h.Low != -1024 || impBelow(t, h, -500) != 2 {
			t.Errorf("bins of %v from %v", h.BinWidth, h.Low)
		}
	})
	t.Run("beyond exact numbers", func(t *testing.T) {
		if st := impStatistics(t, s, 1e20, 1, 2); st.Histogram != nil || st.Max < 1e20 {
			t.Errorf("%+v", st)
		}
	})
}

// Cancelled between the two passes that values in wide steps need.
func TestDicomStoredHistogramCancelled(t *testing.T) {
	s := impServer(t)
	impStatistics(t, s, 2, 0, 2047)
	r, err := s.openVolume("docs", t.Name())
	if err != nil {
		t.Fatal(err)
	}
	base, cancel := context.WithCancel(t.Context())
	ctx := &impContext{Context: base}
	ctx.once = func() { ctx.once = cancel }
	if _, err := dicomVolumeStatistics(ctx, r); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

// impRescaled is a file of a series of its own with the given rescale.
func impRescaled(series int, slope, intercept string, changes ...dicomElement) []byte {
	return impFile(1, append([]dicomElement{
		{0x0020, 0x000E, "UI", fmt.Sprintf("2.25.9%d", series)}, {0x0028, 0x1053, "DS", slope}, {0x0028, 0x1052, "DS", intercept},
	}, changes...)...)
}

// A rescale that puts a value next to a bin's edge: the highest value was
// counted one bin beyond the last.
func TestDicomImportRescaleNextToAnEdge(t *testing.T) {
	s := impServer(t)
	for i, highest := range []uint16{1, 100, 1000, 1500, 2000, 3000} {
		pixels := uint16Value(0) + strings.Repeat(uint16Value(highest), 5)
		file := impRescaled(i, "1", "-7.0e-13", dicomElement{0x0028, 0x0103, "US", uint16Value(1)}, dicomElement{0x7FE0, 0x0010, "OW", pixels})
		impWant(t, impUpload(t, s, nil, file), 200)
		key := fmt.Sprintf("%s/2.25.9%d", impStudyKey, i)
		impMeta(t, impDoc(t, s, key), "importState", "complete")
		r, err := s.openVolume("docs", genID("docs", key, "en_US"))
		if err != nil {
			t.Fatal(err)
		}
		var n int64
		for _, count := range r.manifest.Statistics.Histogram.Counts {
			n += count
		}
		if n != 6 {
			t.Errorf("highest value %d: %d values counted", highest, n)
		}
	}
}

// Whatever numbers a file gives for slope and intercept, the import ends.
func TestDicomImportAnyRescale(t *testing.T) {
	s := impServer(t)
	r := rand.New(rand.NewPCG(3, 4)) // #nosec G404 -- the same numbers in every run
	number := func() float64 {
		v := (r.Float64() + 0.1) * math.Pow(10, float64(r.IntN(60)-30))
		switch r.IntN(6) {
		case 0:
			v = math.Trunc(v)
		case 1:
			v = float64(r.IntN(5000))
		}
		if r.IntN(2) == 0 {
			v = -v
		}
		return cmp.Or(v, 1)
	}
	const files = 400
	slice := func(i, n int) []byte {
		pixels := ""
		for range 6 {
			pixels += uint16Value([]uint16{0, 1, 32767, 32768, 65535, uint16(r.IntN(65536))}[r.IntN(6)]) // #nosec G115 -- in range
		}
		return impRescaled(i, strconv.FormatFloat(number(), 'g', 9, 64), strconv.FormatFloat(number(), 'g', 9, 64),
			dicomElement{0x0008, 0x0018, "UI", fmt.Sprintf("2.25.8%d.%d", i, n)}, dicomElement{0x0008, 0x0060, "CS", []string{"CT", "DX"}[i/2%2]},
			dicomElement{0x0020, 0x0032, "DS", fmt.Sprintf(`0\0\%d`, n)},
			dicomElement{0x0028, 0x0103, "US", uint16Value(uint16(i / 4 % 2))}, dicomElement{0x7FE0, 0x0010, "OW", pixels}) // #nosec G115 -- 0 or 1
	}
	var upload [][]byte
	for i := range files {
		upload = append(upload, slice(i, 0))
		if i%2 == 0 {
			upload = append(upload, slice(i, 1))
		}
	}
	a := impWant(t, impUpload(t, s, nil, upload...), 200)
	if a.Added != files || len(a.Problems) != 0 {
		t.Errorf("%d series stored, problems %+v", a.Added, a.Problems)
	}
	for _, series := range a.Studies[0].Series {
		if series.ImportState != "complete" || series.Error != "" {
			t.Errorf("%+v", series)
		}
	}
}

// Values almost the same, or closer than numbers can tell apart, have
// statistics too.
func TestDicomStatisticsOfSimilarValues(t *testing.T) {
	s := impServer(t)
	for i, rescale := range [][2]string{{"1e-7", "3.7e21"}, {"1e-20", "1e10"}, {"-3e-30", "17"}, {"3.3e3", "3.9439201614895e21"}} {
		impWant(t, impUpload(t, s, nil, impRescaled(i, rescale[0], rescale[1])), 200)
		r, err := s.openVolume("docs", genID("docs", fmt.Sprintf("%s/2.25.9%d", impStudyKey, i), "en_US"))
		if err != nil {
			t.Fatal(err)
		}
		if st := r.manifest.Statistics; st == nil || !(st.Min <= st.Mean && st.Mean <= st.Max && st.StdDev >= 0) {
			t.Errorf("%v: %+v", rescale, st)
		}
	}
}

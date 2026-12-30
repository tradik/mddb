package volume

import (
	"errors"
	"slices"
	"testing"
)

func TestPlan(t *testing.T) {
	for _, tc := range []struct{ rows, cols, bandRows, bands int }{
		{1, 1, 1, 1},
		{512, 512, 512, 1},
		{1024, 512, 1024, 1},
		{1025, 512, 1024, 2},
		{3000, 3000, 174, 18},
		{1, MaxDimension, 1, 1},
		{MaxDimension, 1, MaxDimension, 1},
		{MaxDimension, MaxDimension, 8, 8192},
	} {
		bandRows, bands, err := Plan(tc.rows, tc.cols)
		if err != nil || bandRows != tc.bandRows || bands != tc.bands {
			t.Errorf("Plan(%d, %d) = %d, %d, %v; want %d, %d", tc.rows, tc.cols, bandRows, bands, err, tc.bandRows, tc.bands)
		}
		if bandRows*tc.cols*bytesPerValue > MaxBandBytes || bands > maxBands {
			t.Errorf("Plan(%d, %d) breaks a limit", tc.rows, tc.cols)
		}
		total := 0
		for band := range bands {
			rows := RowsOfBand(tc.rows, bandRows, band)
			if rows < 1 {
				t.Fatalf("band %d of %d×%d is empty", band, tc.rows, tc.cols)
			}
			total += rows
		}
		if total != tc.rows {
			t.Errorf("bands of %d×%d hold %d rows", tc.rows, tc.cols, total)
		}
	}
}

func TestPlanRefusesImpossibleSizes(t *testing.T) {
	for _, size := range [][2]int{
		{0, 1}, {1, 0}, {-1, 5}, {5, -1}, {MaxDimension + 1, 1}, {1, MaxDimension + 1},
		{1, MaxBandBytes}, // a single row wider than a band
	} {
		if _, _, err := Plan(size[0], size[1]); !errors.Is(err, ErrInvalidSize) {
			t.Errorf("Plan(%d, %d): %v", size[0], size[1], err)
		}
	}
}

func TestRowsOfBandOutsideTheSlice(t *testing.T) {
	for _, tc := range [][3]int{{10, 4, 3}, {10, 4, -1}, {0, 4, 0}, {-3, 4, 0}, {10, 0, 0}} {
		if rows := RowsOfBand(tc[0], tc[1], tc[2]); rows != 0 {
			t.Errorf("RowsOfBand%v = %d", tc, rows)
		}
	}
	if rows := RowsOfBand(10, 4, 2); rows != 2 {
		t.Errorf("short last band has %d rows", rows)
	}
}

func TestBandsReassembleTheSlice(t *testing.T) {
	const rows, cols = 3000, 3000
	want := ctLike(rows, cols, 20, false)
	bandRows, bands, err := Plan(rows, cols)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]uint16, rows*cols)
	for band := range bands {
		from := band * bandRows * cols
		to := from + RowsOfBand(rows, bandRows, band)*cols
		chunk, err := EncodeBand(want[from:to], cols)
		if err != nil {
			t.Fatal(err)
		}
		if err := DecodeBandInto(got[from:to], chunk, cols); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatal("the slice changed")
	}
	if SliceDigest(got) != SliceDigest(want) {
		t.Fatal("the digest changed")
	}
}

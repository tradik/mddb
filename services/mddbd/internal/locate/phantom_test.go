package locate

import (
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/segment"
)

// soft are the organs phantom.Plain draws.
var soft = []Organ{Liver, Spleen, LeftKidney, RightKidney, Gallbladder}

// scan draws a body with voxels of the given size.
func scan(b *phantom.Body, how phantom.Lying, inPlane, slice float64) Series {
	s := b.Scan(how, inPlane, slice, phantom.Half)
	return Series{
		Dims:         segment.Dims{Slices: s.Slices, Rows: s.Rows, Columns: s.Columns},
		Spacing:      segment.Spacing{Slice: slice, Row: inPlane, Column: inPlane},
		RowDirection: how[0], ColumnDirection: how[1], SliceDirection: how[2], Reader: s,
	}
}

// extract runs the extraction as a caller does and returns the volume in ml and
// the part of the mask that lies in the drawn organ.
func extract(t *testing.T, s Series, organ Organ, f *Found) (ml, inside float64) {
	t.Helper()
	mask, _, err := segment.Grow(t.Context(), s.Dims, f.Reader, segment.Options{
		Seeds: f.Seeds, Min: f.Min, Max: f.Max, Within: f.Within,
	})
	if err != nil {
		t.Fatal(err)
	}
	stats, err := segment.Measure(t.Context(), mask, s.Reader, &s.Spacing)
	if err != nil {
		t.Fatal(err)
	}
	return *stats.VolumeMm3 / 1000, stats.Mean
}

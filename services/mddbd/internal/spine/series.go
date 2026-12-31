package spine

import "mddb/internal/segment"

// Series is a CT series with values in HU.
type Series struct {
	Dims    segment.Dims
	Spacing segment.Spacing
	// Origin is the place of the first voxel in the patient. Results in mm are
	// relative to the same point, so zero is fine when nothing else is.
	Origin Vec
	// The directions, each of length 1, of rising column, row and slice numbers.
	// With a tilted gantry SliceDirection runs from slice origin to slice origin
	// and Spacing.Slice is the distance along it.
	RowDirection, ColumnDirection, SliceDirection Vec
	// SliceThicknessMm is 0 when it is not known.
	SliceThicknessMm float64
	// Modality is that of the series, "CT" for one that can be measured.
	Modality string
	// Padding is the value outside the scanned field, nil without.
	Padding *int16
	Reader  segment.SliceReader
}

package aorta

import "mddb/internal/spine"

// The types a caller shares with package spine, so that a series read once
// serves both and places look alike in both answers.
type (
	// Series is a CT series with values in HU.
	Series = spine.Series
	// Vec is a place or a direction in the axes of the patient, in mm: x to the
	// left, y to the back, z to the head.
	Vec = spine.Vec
	// Place is a point in the series, in index coordinates and in the patient.
	Place = spine.Place
	// Range holds the indices Start ≤ i < End.
	Range = spine.Range
	// Box is a part of the series.
	Box = spine.Box
)

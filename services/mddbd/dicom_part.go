package main

import (
	"context"

	"mddb/internal/register"
	"mddb/internal/segment"
)

// partBytes is the memory loadDicomPart needs.
func partBytes(d *dicomSeries, box segment.Box) int64 {
	return register.PartBytes(dicomDims(d.manifest), box) + 2*d.sliceValues()
}

// loadDicomPart reads the values of a box of the series.
func loadDicomPart(ctx context.Context, d *dicomSeries, box segment.Box) (*register.Part, error) {
	return register.LoadPart(ctx, d.regionReader(), dicomDims(d.manifest), box)
}

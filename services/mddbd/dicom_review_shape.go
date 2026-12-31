package main

import (
	"math"

	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

// dicomAreaMethod is the error of the estimate of a surface on drawn bodies of
// known area, as a part of it (Structure.AreaMm2).
const dicomAreaMethod = 0.06

func newDicomShape(s *review.Structure, mask *dicomMask, frame *register.Frame) dicomShape {
	bounds, _ := mask.Mask.Bounds() // a stored mask has voxels
	slice, row, column := frame.Spacing()
	extent := func(r segment.Range, mm float64) float64 { return roundTo(float64(r.End-r.Start)*mm, 1) }
	area, volume := s.AreaMm2(), 1000*s.VolumeMl()
	voxel := max(slice, row, column)
	out := dicomShape{ExtentMm: [3]float64{extent(bounds.Columns, column), extent(bounds.Rows, row), extent(bounds.Slices, slice)}}
	if area <= 0 {
		return out
	}
	round := math.Cbrt(36 * math.Pi * volume * volume)
	out.SurfaceMm2, out.Sphericity = roundTo(area, 0), roundTo(round/area, 2)
	// An outline half a voxel off changes the surface of a ball by 2 dr/r of it.
	byOutline := voxel / math.Cbrt(3*volume/(4*math.Pi))
	out.Uncertainty = dicomErrors{
		"extentMm": stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: voxel}),
		"surfaceMm2": stats.Combine(0, stats.Term{Source: stats.SourceMethod, PlusMinus: dicomAreaMethod * area},
			stats.Term{Source: stats.SourceVoxel, PlusMinus: byOutline * area}),
		"sphericity": stats.Combine(2, stats.Term{Source: stats.SourceMethod, PlusMinus: dicomAreaMethod * round / area}),
	}
	return out
}

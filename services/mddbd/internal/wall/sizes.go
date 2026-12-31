package wall

import (
	"math"

	"mddb/internal/stats"
)

// edgeNearMm is how far beyond an opening its own edge may lie. The opening is
// found by a value close to fat, so that thin parts of the layer close it, and
// measured halfway between fat and muscle.
const edgeNearMm = 2

// bridgeShare is by which share of its width the course of the layer over an
// opening, which is drawn from side to side, may lie too far in or out.
const bridgeShare = 0.05

// sizes are the measurements of a place with their errors, and by which share
// the area of the opening changes with the threshold.
func (a *analysis) sizes(f *found) (map[string]Value, float64) {
	s, h := a.sheet, f.hole
	small := h
	if near := s.within(below(f.barriers, a.tones.at(0.5)), h, edgeNearMm); len(near.places) > len(h.places) && !f.byGas {
		h = near
	}
	if f.byGas { // seen as single places with gas in them
		h.area = math.Pi / 4 * h.width * h.length
	}
	large := s.within(below(f.barriers, a.tones.at(0.5+openSpread)), h, edgeNearMm)
	wall := 0.0
	if f.gas {
		wall = 2 * bowelWallMm
	}
	term := func(source string, v float64) stats.Term { return stats.Term{Source: source, PlusMinus: v} }
	half := func(low, middle, high float64) float64 {
		if f.byGas { // the way through is bowel, not fat
			return 0
		}
		return max(math.Abs(high-middle), math.Abs(middle-low))
	}
	size := func(v, low, high, cell float64, source string, voxel float64) Value {
		return Value{Value: round1(v), Unit: "mm", Uncertainty: stats.Combine(1,
			term(source, voxel), term(stats.SourceThreshold, half(low, v, high)), term(stats.SourceMethod, math.Hypot(cell, wall)))}
	}
	bridged := bridgeShare * f.shape.width
	step := s.grid.Size
	step[0] = s.widthOf(middleOfPlaces(h.places))
	out := map[string]Value{
		MeasureOpeningWidth:  size(h.width, small.width, large.width, step[0], stats.SourceVoxel, a.voxelMm),
		MeasureOpeningLength: size(h.length, small.length, large.length, step[2], sourceSlices, a.sliceMm),
		// The rim of a sac is thinner than what can be followed.
		MeasureHeight:    {Value: round1(f.shape.height), Unit: "mm", Uncertainty: stats.Combine(1, term(stats.SourceVoxel, a.voxelMm), term(stats.SourceMethod, math.Hypot(2, bridged)))},
		MeasureSacWidth:  {Value: round1(f.shape.width), Unit: "mm", Uncertainty: stats.Combine(1, term(stats.SourceVoxel, a.voxelMm), term(stats.SourceMethod, 2*leakMm))},
		MeasureSacLength: {Value: round1(f.shape.length), Unit: "mm", Uncertainty: stats.Combine(1, term(sourceSlices, a.sliceMm), term(stats.SourceMethod, 2*leakMm))},
	}
	area := math.Pi / 4 * (h.width*a.sliceMm + h.length*a.voxelMm) / 100
	out[MeasureOpeningArea] = Value{Value: stats.Rounded(h.area/100, 2), Unit: "cm²", Uncertainty: stats.Combine(2,
		term(stats.SourceVoxel, area), term(stats.SourceThreshold, half(small.area, h.area, large.area)/100), term(stats.SourceMethod, math.Pi/4*wall*(h.width+h.length)/200))}
	voxel := max(a.voxelMm, a.sliceMm/2)
	out[MeasureVolume] = Value{Value: round1(f.shape.ml), Unit: "ml", Uncertainty: stats.Combine(1,
		term(stats.SourceVoxel, f.shape.surfaceMl*voxel/a.voxelMm), term(stats.SourceMethod, math.Hypot(0.05*f.shape.ml, bridged*h.area/1000)))}
	width, sac := out[MeasureOpeningWidth], out[MeasureSacWidth]
	out[MeasureNeckToSac] = Value{Value: stats.Rounded(width.Value/sac.Value, 2), Unit: "",
		Uncertainty: stats.Ratio(2, width.Value, sac.Value, width.Uncertainty, sac.Uncertainty)}
	f.hole = h
	return out, max(math.Abs(large.area-h.area), math.Abs(h.area-small.area)) / max(1, h.area)
}

const (
	// midlineMm is how far from the middle between the rectus muscles an opening
	// counts as one of the midline, and groinUp and groinFrom enclose the groin
	// above the pubic bones.
	midlineMm, groinUp, groinFrom = 25, 50, 20
	// navelHeight is how far above and below it a place is at the umbilicus.
	navelHeight = 15
)

// location names the place of an opening on the sheet.
func (a *analysis) location(x, z int, atNavel bool) (name, side string) {
	s := a.sheet
	aside := float64(x-arcRays) * s.widthOf(x, z)
	if a.navel.found {
		aside = float64(x-a.navel.x) * s.widthOf(x, z)
	}
	if aside < 0 {
		side = SideRight
	} else {
		side = SideLeft
	}
	switch {
	case a.bone != nil && s.height(z) < a.bone.top+groinUp && math.Abs(aside) > groinFrom:
		return LocationGroin, side
	case math.Abs(aside) > midlineMm:
		return LocationLateral, side
	case atNavel:
		return LocationUmbilicus, ""
	}
	return a.alongMidline(z), ""
}

// alongMidline names a row of the midline by the umbilicus.
func (a *analysis) alongMidline(z int) string {
	if !a.navel.found {
		return LocationMidline
	}
	switch up := float64(z-a.navel.z) * a.sheet.grid.Size[2]; {
	case up > navelHeight:
		return LocationAboveUmbilicus
	case up < -navelHeight:
		return LocationBelowUmbilicus
	}
	return LocationUmbilicus
}

// confidenceOf is the share of the checks that were passed.
func confidenceOf(checks []Check) float64 {
	n := 0.0
	for _, c := range checks {
		if c.Passed {
			n++
		}
	}
	return math.Round(100*n/float64(len(checks))) / 100
}

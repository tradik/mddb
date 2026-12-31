package wall

import (
	"slices"

	"mddb/internal/stats"
)

// result takes the third largest calibre, so that one plane with two structures
// side by side does not decide.
func (s *grooveSide) result(b *baseline, voxel float64) *GroinSide {
	radii := slices.Clone(s.radius)
	slices.Sort(radii)
	cell := b.Grid.Size[0]
	return &GroinSide{
		AreaCm2: round1(slices.Max(s.area)),
		CalibreMm: Value{
			Value: round1(2 * radii[len(radii)-3]), Unit: "mm",
			Uncertainty: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: max(voxel, cell)}, stats.Term{Source: stats.SourceMethod, PlusMinus: 2 * cell}),
		},
		VolumeMl: Value{
			Value: round1(s.ml), Unit: "ml",
			Uncertainty: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: s.surfaceMl * max(voxel, cell) / 2}),
		},
		GasMl: round1(s.gasMl),
	}
}

// groinPlaces suggests a groin that holds more than a normal cord.
func (a *analysis) groinPlaces(g *Groin, sides [2]*grooveSide) {
	if !g.Assessable {
		return
	}
	o := &a.opts
	for side, s := range [2]*GroinSide{g.Right, g.Left} {
		excess := g.AsymmetryMl.Value
		name := SideLeft
		if side == 0 {
			excess, name = -excess, SideRight
		}
		var reasons []string
		if s.CalibreMm.Value >= o.MinGrooveCalibreMm {
			reasons = append(reasons, "A structure in the fat in front of the pubic bone is thicker than a normal cord.")
		}
		if s.GasMl >= leastGrooveGasMl {
			reasons = append(reasons, "There is gas in the groin, as in bowel.")
		}
		larger := excess >= o.MinGrooveExcessMl && s.CalibreMm.Value >= enlarged*o.MinGrooveCalibreMm
		if larger {
			reasons = append(reasons, "This side holds clearly more than the other.")
		}
		if len(reasons) == 0 {
			continue
		}
		at := sides[side].centre
		for axis := range at {
			at[axis] /= sides[side].ml
		}
		mask, box := a.maskOfPlanes(sides[side].cells)
		place := PlaceToReview{
			Kind: KindGroin, Location: LocationGroin, Side: name, Level: a.level(at[2]), Centre: locate(a.Geometry, at), Box: box, Mask: mask,
			Reasons: reasons,
			Measurements: map[string]Value{
				MeasureCalibre: s.CalibreMm, MeasureVolume: s.VolumeMl,
				MeasureExcess: {Value: round1(excess), Unit: "ml", Uncertainty: g.AsymmetryMl.Uncertainty},
			},
			Checks: []Check{
				{"landmarksFound", true},
				{"calibreAboveError", s.CalibreMm.Value-s.CalibreMm.Uncertainty.PlusMinus >= enlarged*o.MinGrooveCalibreMm},
				{"largerThanOtherSide", larger},
				{"gasPresent", s.GasMl >= leastGrooveGasMl},
				{"thinSlices", a.sliceMm <= thinSliceMm},
			},
		}
		place.Confidence = confidenceOf(place.Checks)
		a.wall.PlacesToReview = append(a.wall.PlacesToReview, place)
	}
}

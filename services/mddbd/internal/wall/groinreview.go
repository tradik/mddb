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
	out := &GroinSide{
		VolumeMl: Value{
			Value: round1(s.ml), Unit: "ml",
			Uncertainty: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: s.surfaceMl * max(voxel, cell) / 2}),
		},
		GasMl: round1(s.gasMl),
	}
	largest, radius := slices.Max(s.area), radii[len(radii)-3]
	if largest == 0 {
		out.Reason = reasonNoStructure
		return out
	}
	out.AreaCm2 = new(round1(largest))
	if radius == 0 {
		out.Reason = reasonFewPlanes
		return out
	}
	out.CalibreMm = &Value{
		Value: round1(2 * radius), Unit: "mm",
		Uncertainty: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: max(voxel, cell)}, stats.Term{Source: stats.SourceMethod, PlusMinus: 2 * cell}),
	}
	return out
}

const (
	reasonNoStructure = "no structure was found in the fat in front of the pubic bone"
	reasonFewPlanes   = "a structure shows over too little height to measure its diameter"
)

// calibre is the diameter and its lower end, 0 when it was not measured.
func (s *GroinSide) calibre() (mm, atLeast float64) {
	if s.CalibreMm == nil {
		return 0, 0
	}
	return s.CalibreMm.Value, s.CalibreMm.Value - s.CalibreMm.Uncertainty.PlusMinus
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
		calibre, atLeast := s.calibre()
		if calibre >= o.MinGrooveCalibreMm {
			reasons = append(reasons, "A structure in the fat in front of the pubic bone is thicker than a normal cord.")
		}
		if s.GasMl >= leastGrooveGasMl {
			reasons = append(reasons, "There is gas in the groin, as in bowel.")
		}
		larger := excess >= o.MinGrooveExcessMl && calibre >= enlarged*o.MinGrooveCalibreMm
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
				MeasureVolume: s.VolumeMl,
				MeasureExcess: {Value: round1(excess), Unit: "ml", Uncertainty: g.AsymmetryMl.Uncertainty},
			},
			Checks: []Check{
				{"landmarksFound", true},
				{"calibreAboveError", atLeast >= enlarged*o.MinGrooveCalibreMm},
				{"largerThanOtherSide", larger},
				{"gasPresent", s.GasMl >= leastGrooveGasMl},
				{"thinSlices", a.sliceMm <= thinSliceMm},
			},
		}
		if s.CalibreMm != nil {
			place.Measurements[MeasureCalibre] = *s.CalibreMm
		}
		place.Confidence = confidenceOf(place.Checks)
		a.wall.PlacesToReview = append(a.wall.PlacesToReview, place)
	}
}

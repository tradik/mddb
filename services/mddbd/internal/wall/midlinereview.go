package wall

import (
	"fmt"
	"math"
	"slices"
)

// stableShare is up to which share of a distance its error counts as small.
const stableShare = 0.25

// widestRow is the row with the largest distance between two rows. One in which
// the edges of the muscles show themselves comes first: only there it has a place.
func (p *separation) widestRow(from, to int) int {
	best := from
	for z := from + 1; z < to; z++ {
		shows, showed := !math.IsNaN(p.own[z]), !math.IsNaN(p.own[best])
		if shows && !showed || shows == showed && p.smooth[z] > p.smooth[best] {
			best = z
		}
	}
	return best
}

// middle is the place between the muscles in a row, and its column of the sheet.
func (p *separation) middle(row int) (Place, int) {
	s, x := p.sheet, arcRays
	if !math.IsNaN(p.own[row]) {
		x = (p.gaps[row].from + p.gaps[row].to) / 2
	}
	return locate(s.Geometry, s.place(x, s.edge[s.at(x, row)], row)), x
}

// review is the suggestion for a part of the midline whose largest distance, in
// the given row, is above the reference by more than its error.
func (p *separation) review(part MidlineSegment, row int) PlaceToReview {
	at, x := p.middle(row)
	width := *p.value(row)
	ribs := !math.IsNaN(p.own[row]) && p.location(row, at).NearCostalMargin
	place := PlaceToReview{
		Kind: KindSeparation, Location: p.alongMidline(row), Level: p.level(at.Mm[2]), Clock: clock(x), Centre: at, Box: p.boxOf(at, part, width.Value),
		Measurements: map[string]Value{MeasureSeparation: width, MeasureSeparationLength: part.LengthMm}, Segment: &part,
		Reasons: p.separationReasons(part, ribs),
		Checks: []Check{
			{"endsSeen", !part.AtLeast}, {"awayFromRibs", !ribs}, {"edgesStable", width.Uncertainty.PlusMinus <= stableShare*width.Value},
			{"thinSlices", p.sliceMm <= thinSliceMm},
		},
	}
	place.Confidence = confidenceOf(place.Checks)
	return place
}

// boxOf encloses the space between the muscles over the height of the part.
func (p *separation) boxOf(at Place, part MidlineSegment, width float64) Box {
	half := width/2 + p.voxelMm
	box := p.Box(Vec{at.Mm[0] - half, at.Mm[1] - half, part.BottomZMm}, Vec{at.Mm[0] + half, at.Mm[1] + half, part.TopZMm})
	return Box{Slices: Range(box.Slices), Rows: Range(box.Rows), Columns: Range(box.Columns)}
}

func (p *separation) separationReasons(part MidlineSegment, ribs bool) []string {
	where := "Over this height"
	if part.TopLevel != "" && part.BottomLevel != "" {
		where = "From " + part.TopLevel + " to " + part.BottomLevel
		if part.TopLevel == part.BottomLevel {
			where = "At " + part.TopLevel
		}
	}
	reference, basis := p.opts.MidlineReferenceMm, "the limit set for this analysis"
	if reference == DefaultMidlineReferenceMm {
		basis = "the distance above which the guideline of the European Hernia Society of 2021 (doi:10.1093/bjs/znab128) speaks of a rectus diastasis"
	}
	out := []string{
		fmt.Sprintf("%s the rectus muscles are more than %g mm apart, at the widest place by more than the measurement error. The reference is %s.", where, reference, basis),
		"Check in the slices whether the muscles are really this far apart or whether the outline of a muscle is wrong.",
	}
	if part.AtLeast {
		out = append(out, "The part goes on where the distance does not show, so it is at least this long.")
	}
	if slices.ContainsFunc(p.wall.PlacesToReview, func(o PlaceToReview) bool {
		return o.Kind == KindWallOpening && o.Centre.Mm[2] >= part.BottomZMm && o.Centre.Mm[2] <= part.TopZMm
	}) {
		out = append(out, "An opening in the wall is listed at this height. It can make the distance look larger.")
	}
	if ribs {
		out = append(out, "The widest place lies near the ribs. There the muscles run apart along the ribs in everyone.")
	}
	return out
}

package wall

import (
	"math"
	"slices"

	"mddb/internal/stats"
)

// midlineErrorMm: the edge of a rectus muscle gets thin gradually, so where it
// ends depends on the least thickness.
const midlineErrorMm = 3

// separation is the distance between the rectus muscles over the height.
type separation struct {
	*analysis
	// own is that of every row, and smooth the median over overMm, NaN where it
	// does not show.
	own, smooth []float64
	gaps        []gap
}

// separate measures every row, and lists the widths that show.
func (a *analysis) separate() (p *separation, all []float64) {
	n := a.sheet.grid.NZ
	p = &separation{analysis: a, own: make([]float64, n), smooth: make([]float64, n), gaps: make([]gap, n)}
	for z := range n {
		g, ok := a.sheet.widthAt(z, a.tones.at(layerPart))
		if p.own[z] = math.NaN(); ok {
			p.own[z], p.gaps[z] = g.mm, g
			all = append(all, g.mm)
		}
	}
	reach := max(1, int(overMm/2/a.sheet.grid.Size[2]))
	for z := range n {
		w, ok := medianAround(p.own, z, reach)
		if p.smooth[z] = w; !ok {
			p.smooth[z] = math.NaN()
		}
	}
	return p, all
}

// measureMidline fills in the distances between the rectus muscles.
func (a *analysis) measureMidline() {
	s, m := a.sheet, &a.wall.Midline
	m.Profile, m.AboveReference, m.StandardPlaces = []MidlinePoint{}, []MidlineSegment{}, []StandardPlace{}
	p, all := a.separate()
	if len(all) < leastRows {
		m.Reason = "the edges of the rectus muscles do not show"
		return
	}
	m.Assessable = true
	slices.Sort(all)
	median := round1(all[len(all)/2])
	m.MedianWidthMm = &median
	every := max(1, int(profileMm/s.grid.Size[2]))
	for z := s.grid.NZ - 1; z >= 0; z -= every {
		point := MidlinePoint{ZMm: round1(s.height(z)), Level: a.level(s.height(z))}
		if v := p.value(z); v != nil {
			point.WidthMm, point.PlusMinusMm = &v.Value, &v.Uncertainty.PlusMinus
		}
		m.Profile = append(m.Profile, point)
	}
	var widest []int
	m.AboveReference, widest = p.segments(a.opts.MidlineReferenceMm)
	m.StandardPlaces = p.standard()
	for i := range m.AboveReference {
		if m.AboveReference[i].BeyondMeasurementError {
			a.wall.PlacesToReview = append(a.wall.PlacesToReview, p.review(m.AboveReference[i], widest[i]))
		}
	}
	at := -1
	for z, w := range p.smooth {
		if !math.IsNaN(w) && !math.IsNaN(p.own[z]) && (at < 0 || w > p.smooth[at]) {
			at = z
		}
	}
	if at < 0 {
		return
	}
	place, _ := p.middle(at)
	m.Widest, m.WidestAt = p.value(at), &place
	m.WidestLocation = p.location(at, place)
}

// value is the distance at a row with its error, nil where it does not show.
func (p *separation) value(z int) *Value {
	if math.IsNaN(p.smooth[z]) {
		return nil
	}
	s, spread := p.sheet, 0.0
	if !math.IsNaN(p.own[z]) {
		for _, off := range []float64{-openSpread, openSpread} {
			if g, ok := s.widthAt(z, p.tones.at(layerPart+off)); ok {
				spread = max(spread, math.Abs(g.mm-p.own[z]))
			}
		}
	}
	return &Value{Value: round1(p.smooth[z]), Unit: "mm", Uncertainty: stats.Combine(1,
		stats.Term{Source: stats.SourceVoxel, PlusMinus: max(p.voxelMm, s.grid.Size[0])},
		stats.Term{Source: stats.SourceThreshold, PlusMinus: spread},
		stats.Term{Source: stats.SourceMethod, PlusMinus: midlineErrorMm})}
}

// MidlineSegment is a part of the midline over which the rectus muscles are
// farther apart than the reference.
type MidlineSegment struct {
	TopZMm    float64 `json:"topZMm"`
	BottomZMm float64 `json:"bottomZMm"`
	// TopLevel and BottomLevel are the vertebrae at the two ends.
	TopLevel    string  `json:"topLevel,omitempty"`
	BottomLevel string  `json:"bottomLevel,omitempty"`
	LengthMm    Value   `json:"lengthMm"`
	WidestMm    float64 `json:"widestMm"`
	// BeyondMeasurementError: WidestMm less its error is above the reference, too.
	// Such a segment is a place to review.
	BeyondMeasurementError bool `json:"beyondMeasurementError"`
	// AtLeast: the part goes on where the distance does not show or was not looked
	// at, so it is at least this long.
	AtLeast bool `json:"atLeast"`
}

// leastSegmentMm is the least length of a segment. The widths are medians over
// twice of it.
const leastSegmentMm = overMm / 2

// run is the rows around z whose distance is above a limit.
func (p *separation) run(z int, limit float64) (from, to int) {
	from, to = z, z
	for from >= 0 && p.smooth[from] > limit {
		from--
	}
	for to < len(p.smooth) && p.smooth[to] > limit {
		to++
	}
	return from + 1, max(from+1, to)
}

// segments lists the parts of the midline above the reference, from the head to
// the feet, each with the row in which the distance is largest.
func (p *separation) segments(reference float64) (out []MidlineSegment, rows []int) {
	out = []MidlineSegment{}
	s, step := p.sheet, p.sheet.grid.Size[2]
	unknown := func(z int) bool { return z < 0 || z >= len(p.smooth) || math.IsNaN(p.smooth[z]) }
	for z := len(p.smooth) - 1; z >= 0; z-- {
		above := p.smooth[z] > reference // an unknown distance is not above
		if !above {
			continue
		}
		from, to := p.run(z, reference)
		z = from
		length := float64(to-from) * step
		if length < leastSegmentMm {
			continue
		}
		widest := p.widestRow(from, to)
		// How long it is with the widths at both ends of their error.
		apart, spread := p.value(widest).Uncertainty.PlusMinus, 0.0
		for _, limit := range []float64{reference - apart, reference + apart} {
			a, b := p.run(widest, limit)
			spread = max(spread, math.Abs(float64(b-a)*step-length))
		}
		rows = append(rows, widest)
		low, high := s.height(from)-step/2, s.height(to-1)+step/2
		out = append(out, MidlineSegment{
			TopZMm: round1(high), BottomZMm: round1(low), TopLevel: p.level(high), BottomLevel: p.level(low), WidestMm: round1(p.smooth[widest]),
			BeyondMeasurementError: p.smooth[widest]-apart > reference,
			AtLeast:                unknown(from-1) || unknown(to),
			LengthMm: Value{Value: round1(length), Unit: "mm", Uncertainty: stats.Combine(0,
				stats.Term{Source: stats.SourceVoxel, PlusMinus: step},
				stats.Term{Source: stats.SourceThreshold, PlusMinus: spread})},
		})
	}
	return out, rows
}

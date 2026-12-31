package wall

import "mddb/internal/stats"

const (
	// stripFrom and stripTo enclose, in mm in front of the vertebral column, the
	// space behind the heart in which the oesophagus runs.
	stripFrom, stripTo = 8, 55
	// besideColumn is how far to the side lung is looked for.
	besideColumn = 75
	// bothSides is the part of the rows of the strip that must have lung on both
	// sides, and aboveIt the number of planes above that must have it, too.
	bothSides, aboveIt = 0.4, 3
	// hiatusUp is how far above the opening is looked in mm.
	hiatusUp = 130
	// missedPlanes may lie between two planes with more than the normal content.
	missedPlanes = 1
)

const (
	reasonNoColumn = "the vertebral column is not known at this height"
	reasonNoChest  = "the lower chest is not in the scan"
)

// hiatus looks above the opening of the diaphragm for gas and fat.
func (a *analysis) hiatus() {
	h := &a.wall.Hiatus
	h.Reason = reasonNoChest
	if chest(a.Planes, a.lung) == a.Grid.NZ {
		return
	}
	h.Reason = reasonNoColumn
	level, run := -1, 0
	strips := map[int]strip{}
	for z := a.Grid.NZ - 1; z >= 0; z-- {
		x, front, ok := a.frontOfColumn(a.Height(z))
		if !ok {
			continue
		}
		s := a.stripOf(z, x, front)
		if !s.both {
			if level >= 0 {
				break
			}
			run = 0
			continue
		}
		strips[z] = s
		if run++; run > aboveIt {
			level = z
		}
	}
	if a.opts.Spine != nil {
		h.Reason = reasonNoChest
	}
	if level < 0 {
		return
	}
	h.Assessable, h.Reason = true, ""
	x, front, _ := a.frontOfColumn(a.Height(level))
	at := locate(a.Geometry, Vec{x, front - (stripFrom+stripTo)/2, a.Height(level)})
	h.Level = &at
	a.aboveHiatus(level, strips, at)
}

// aboveHiatus measures how far more than the normal content reaches up.
func (a *analysis) aboveHiatus(level int, strips map[int]strip, at Place) {
	h, o := &a.wall.Hiatus, &a.opts
	step := a.Grid.Size[2]
	var cells []int
	top, missed, gas, fat, width := level-1, 0, 0.0, 0.0, 0.0
	for z := level; z < a.Grid.NZ && a.Height(z)-a.Height(level) <= hiatusUp && missed <= missedPlanes; z++ {
		c := a.contentOf(z, strips[z])
		if c.gasMm < o.MinHiatusGasMm && c.fatCm2 < o.MinHiatusFatCm2 {
			missed++
			continue
		}
		if z == level {
			width = c.widthMm
		}
		top, missed = z, 0
		gas, fat = max(gas, c.gasMm), max(fat, c.fatCm2)
		cells = append(cells, c.cells...)
	}
	above := Value{
		Value: float64(top-level+1) * step, Unit: "mm",
		Uncertainty: stats.Combine(1, stats.Term{Source: sourceSlices, PlusMinus: max(step, a.sliceMm)}, stats.Term{Source: stats.SourceMethod, PlusMinus: 2 * step}),
	}
	h.AboveMm = &above
	if width > 0 {
		h.WidthMm = &Value{Value: round1(width), Unit: "mm", Uncertainty: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: 2 * a.Grid.Size[0]}, stats.Term{Source: stats.SourceMethod, PlusMinus: width / 4})}
	}
	if above.Value < o.MinHiatusExtentMm {
		return
	}
	mask, box := a.maskOfPlanes(cells)
	p := PlaceToReview{
		Kind: KindHiatus, Location: LocationHiatus, Level: a.level(at.Mm[2]), Centre: at, Box: box, Mask: mask,
		Measurements: map[string]Value{MeasureAboveDiaphragm: above},
		Checks: []Check{
			{"landmarksFound", true}, {"gasPresent", gas >= o.MinHiatusGasMm}, {"fatPresent", fat >= o.MinHiatusFatCm2},
			{"openingTraced", h.WidthMm != nil}, {"thinSlices", a.sliceMm <= thinSliceMm},
		},
	}
	if h.WidthMm != nil {
		p.Measurements[MeasureHiatusWidth] = *h.WidthMm
	}
	if gas >= o.MinHiatusGasMm {
		p.Reasons = append(p.Reasons, "Gas wider than in a normal oesophagus lies behind the heart, above the opening of the diaphragm.")
	}
	if fat >= o.MinHiatusFatCm2 {
		p.Reasons = append(p.Reasons, "More fat than usual lies behind the heart, above the opening of the diaphragm.")
	}
	p.Confidence = confidenceOf(p.Checks)
	a.wall.PlacesToReview = append(a.wall.PlacesToReview, p)
}

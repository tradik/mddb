package aorta

// inside is what a square grid over a cross-section shows.
type inside struct {
	// bright is the value of blood with contrast agent.
	bright float64
	// lumenMm2 is its area, 0 without contrast agent.
	lumenMm2 float64
	// second is the area in mm² of the smaller of two parts of the blood with a
	// thin line between them, 0 without, and secondHu its value.
	second, secondHu float64
	secondAt         [2]float64
	// gas is the area in mm² of small spots of gas in the vessel or at its wall.
	gas   float64
	gasAt [2]float64
	metal bool
}

const (
	gridMm     = 0.6 // finer than the line between two channels
	gridMargin = 8.0 // mm around the outline
	gasValue   = -300
	gasReach   = 2.0 // mm outside the outline
	gasLargest = 60  // mm²: a larger spot is lung or bowel
	metalLeast = 10  // mm²
	// A line between two channels is darker than both sides of it by this part
	// of the difference between blood and soft tissue.
	lineDepth = 0.25
	// channelLeast is the least part of the blood that is a channel.
	channelLeast = 0.08
	// smearedMm²: smaller parts come from side branches and the wall.
	channelMm2 = 12
)

func (f *field) insideOf(s *section, v *vessel, reach float64) inside {
	g := f.gridAt(s, reach)
	var out inside
	metal := g.parts(func(i int) bool { return g.values[i] >= metalValue })
	for _, p := range metal {
		out.metal = out.metal || float64(len(p))*gridMm*gridMm >= metalLeast
	}
	for _, p := range g.parts(func(i int) bool { return g.values[i] < gasValue }) {
		if area := float64(len(p)) * gridMm * gridMm; area <= gasLargest && g.near(p, gasReach) && !g.atBorder(p) {
			out.gas += area
			out.gasAt = g.middle(p)
		}
	}
	if v.contrast {
		g.channels(&out, v.soft)
	}
	return out
}

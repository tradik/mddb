package aorta

import "math"

// node is a place on the centreline with what is known about the vessel there.
type node struct {
	at vec
	// prior is the radius in mm to expect.
	prior float64
	// trusted: the radius was seen there. Otherwise it comes from the places
	// above and below.
	trusted bool
}

// lineOf turns circles of the survey into places every sectionMm and a radius
// for each.
func (s *survey) lineOf(circles []circle, heights []int) []node {
	line := make([]node, len(circles))
	for i, c := range circles {
		line[i] = node{vec{c.x, c.y, s.height(heights[i])}, c.r, c.round >= roundEnough}
	}
	bridge(line)
	for i := range line {
		line[i].trusted = true // for the first look
	}
	return resampled(smoothLine(line, 1.5*sectionMm/s.cell[2]*lineSigma))
}

// bridge takes the radii that are not trusted from the trusted ones beside them.
func bridge(line []node) {
	var before *node
	start := 0
	for i := range line {
		now := &line[i]
		if !now.trusted {
			continue
		}
		if before == nil {
			before = now
		}
		gap := line[start:i]
		for k := range gap {
			gap[k].prior = before.prior + (now.prior-before.prior)*float64(k+1)/float64(len(gap)+1)
		}
		before, start = now, i+1
	}
	if before != nil {
		for k := range line[start:] {
			line[start+k].prior = before.prior
		}
	}
}

// smoothLine moves every place to the weighted mean of those beside it. Beyond
// the ends the line goes on straight, so that its direction is kept there.
func smoothLine(line []node, sigma float64) []node {
	reach, last := int(math.Ceil(2.5*sigma)), len(line)-1
	at := func(i int) vec {
		switch {
		case i < 0:
			return line[0].at.times(2).minus(line[min(-i, last)].at)
		case i > last:
			return line[last].at.times(2).minus(line[max(2*last-i, 0)].at)
		}
		return line[i].at
	}
	out := append([]node(nil), line...)
	for i := range out {
		var sum vec
		var weights float64
		for d := -reach; d <= reach; d++ {
			w := math.Exp(-float64(d*d) / (2 * sigma * sigma))
			sum, weights = sum.plus(at(i+d).times(w)), weights+w
		}
		out[i].at = sum.times(1 / weights)
	}
	return out
}

// resampled gives nodes every sectionMm along a line.
func resampled(line []node) []node {
	out := []node{line[0]}
	next, walked := sectionMm, 0.0
	for i := 1; i < len(line); i++ {
		a, b := &line[i-1], &line[i]
		step := b.at.minus(a.at)
		length := step.length()
		for ; next <= walked+length; next += sectionMm {
			t := (next - walked) / length
			out = append(out, node{a.at.plus(step.times(t)), a.prior + t*(b.prior-a.prior), a.trusted && b.trusted})
		}
		walked += length
	}
	return out
}

// frames sets a cross-section on every place of a line. The axes are handed on
// from the feet up, so that left and front are those of the patient in all of the
// vessel below the arch.
func frames(line []node) []frame {
	out := make([]frame, len(line))
	next := upright
	for i := len(line) - 1; i >= 0; i-- {
		next = next.turned(line[i].at, line[min(i+1, len(line)-1)].at.minus(line[max(i-1, 0)].at))
		out[i] = next
	}
	return out
}

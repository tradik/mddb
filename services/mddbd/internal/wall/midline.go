package wall

import (
	"math"
	"slices"
)

const (
	// startMm is about where a rectus muscle lies beside the middle, and startNear
	// and startFar enclose where one is looked for.
	startMm, startNear, startFar = 45, 8, 65
	// rectusMm is the least thickness of a rectus muscle.
	rectusMm = 5
	// notchMm is the width of a vessel or a notch that does not end a muscle.
	notchMm = 2.5
	// riseMm is how far the outer side of a muscle may lie from that of the place
	// beside it. Bowel behind the linea alba lies deeper.
	riseMm = 1
	// overMm is the height over which a width is taken as the median.
	overMm = 20.0
	// leastRows is the least number of measured rows for a profile.
	leastRows = 5
	// profileMm is the distance of the points of the profile.
	profileMm = 10.0
)

// gap is the space between the rectus muscles in a row, between two columns of
// the sheet.
type gap struct {
	mm       float64
	from, to int
}

// widthAt is the distance between the rectus muscles in a row; ok is false where
// an edge does not show. Each muscle is followed along its outer side from beside
// the middle to where it ends.
func (s *sheet) widthAt(z int, layerHu float64) (g gap, ok bool) {
	size := s.widthOf(arcRays, z)
	from, depthA, okA := s.muscleEnd(z, 1, size, layerHu)
	to, depthB, okB := s.muscleEnd(z, -1, size, layerHu)
	switch {
	case !okA || !okB:
		return gap{}, false
	case from >= to: // the muscles meet
		return gap{from: (from + to) / 2, to: (from + to) / 2}, true
	}
	p, q := s.place(from, depthA, z), s.place(to, depthB, z)
	return gap{max(0, math.Hypot(p[0]-q[0], p[1]-q[1])-size), from, to}, true
}

// muscleEnd follows the rectus muscle on one side towards the middle: from the
// right side of the patient with step 1, from the left with -1.
func (s *sheet) muscleEnd(z, step int, size, layerHu float64) (x int, depth float64, ok bool) {
	x, at, ok := s.muscleStart(z, step, size, layerHu)
	if !ok {
		return 0, 0, false
	}
	end, notch := x, int(notchMm/size)
	last := at
	for missed := 0; missed <= notch; {
		x += step
		if step*(x-arcRays) > int(startFar/size) { // it goes on beyond the middle
			return end, float64(last), true
		}
		if !s.shows(x, z) {
			return 0, 0, false
		}
		if d, solid := s.solidNear(x, z, last, riseMm+missed/2, layerHu); solid {
			end, last, missed = x, d, 0
			continue
		}
		missed++
	}
	return end, float64(last), true
}

// shows reports whether the outer side of the layer can be judged at a place.
func (s *sheet) shows(x, z int) bool {
	at := s.at(x, z)
	return s.skipped[at] == skipNothing || s.skipped[at] == skipThin && s.hollow != nil && s.hollow[at]
}

// muscleStart looks for the muscle on one side, close to startMm first.
func (s *sheet) muscleStart(z, step int, size, layerHu float64) (x, depth int, ok bool) {
	for off := range int(startFar / size) {
		for _, mm := range []float64{startMm + float64(off)*size, startMm - float64(off)*size} {
			x = arcRays - step*int(mm/size)
			if mm < startNear || mm > startFar || !s.shows(x, z) || !s.seen[s.at(x, z)] {
				continue
			}
			if depth, ok = s.solidNear(x, z, int(math.Round(s.edge[s.at(x, z)])), riseMm, layerHu); ok {
				return x, depth, true
			}
		}
	}
	return 0, 0, false
}

// solidNear looks for the outer side of a muscle near a depth: from there it is
// solid for rectusMm.
func (s *sheet) solidNear(x, z, near, rise int, layerHu float64) (depth int, ok bool) {
	value := func(depth int) float64 { return float64(s.hu[s.cell(x, depth, z)]) }
	high, low := min(near+rise, s.grid.NY-inwards-2), max(near-rise, rectusMm-inwards)
	for depth = high; depth >= low; depth-- {
		if value(depth) < layerHu || depth == high && value(depth+1) >= layerHu {
			continue
		}
		for deeper := 1; deeper < rectusMm; deeper++ {
			if value(depth-deeper) < layerHu {
				return 0, false
			}
		}
		return depth, true
	}
	return 0, false
}

// medianAround is the median of the known values near a place, when at least
// half of them are known.
func medianAround(values []float64, z, reach int) (float64, bool) {
	var near []float64
	for i := max(0, z-reach); i <= min(len(values)-1, z+reach); i++ {
		if !math.IsNaN(values[i]) {
			near = append(near, values[i])
		}
	}
	if len(near) <= reach {
		return 0, false
	}
	slices.Sort(near)
	return near[len(near)/2], true
}

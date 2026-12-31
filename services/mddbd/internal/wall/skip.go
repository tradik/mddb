package wall

import "math"

// Why a place of the sheet was not looked at.
const (
	skipNothing uint8 = iota
	skipNoBody
	skipCut
	skipLung
	skipThin
	skipThigh
)

var skipReasons = map[uint8]string{
	skipCut:  "the body reaches beyond the scanned field",
	skipLung: "lung lies behind the wall, so it is the chest",
	skipThin: "too little fat lies between the skin and the muscles",
}

const (
	// lungDeep is how deep behind the layer lung is looked for in mm.
	lungDeep = 35
	// thinMm is the least thickness of fat over the layer.
	thinMm = 2
	// cutRays is how far beside a cut outline nothing is measured.
	cutRays = 6
	// leastArcCm2 is the least area of a part that is listed as not looked at.
	leastArcCm2 = 10
)

// skip marks the places that cannot be judged.
func (s *sheet) skip(lung []bool, bone *pelvis) {
	cut := make([]map[int]bool, s.Grid.NZ)
	for z := range cut {
		cut[z] = map[int]bool{}
		for _, i := range s.CutCells(z) {
			x, y := s.Cell(i)
			ray := int(math.Round(math.Atan2(x-s.centre[z][0], s.centre[z][1]-y) / (2 * math.Pi) * rays))
			for off := -cutRays; off <= cutRays; off++ {
				cut[z][(ray+off+2*rays)%rays] = true
			}
		}
	}
	for z := range s.grid.NZ {
		plane := max(0, min(s.Grid.NZ-1, int(math.Round((s.height(z)-s.First[2])/s.Grid.Size[2]))))
		for x := range across {
			i := s.at(x, z)
			switch {
			case !s.valid[plane]:
				s.skipped[i] = skipNoBody
			case cut[plane][rayOf(x)]:
				s.skipped[i] = skipCut
			case bone != nil && bone.belowLigament(s.place(x, 0, z)):
				s.skipped[i] = skipThigh
			case s.lungBehind(lung, x, z):
				s.skipped[i] = skipLung
			case s.top[i]-s.edge[i] < skinDeep+thinMm:
				s.skipped[i] = skipThin
			}
		}
	}
}

func (s *sheet) lungBehind(lung []bool, x, z int) bool {
	for depth := 0.0; depth <= lungDeep; depth += 3 {
		if i, ok := s.At(s.place(x, -depth, z)); ok && lung[i] {
			return true
		}
	}
	return false
}

// notAssessed lists the larger parts that were not looked at, and the share of
// the sheet that was.
func (s *sheet) notAssessed() (share float64, arcs []Arc) {
	g := s.flat()
	arcs = []Arc{}
	good, all := 0, 0
	for _, why := range s.skipped {
		if why != skipNoBody && why != skipThigh {
			all++
		}
		if why == skipNothing {
			good++
		}
	}
	for _, why := range []uint8{skipCut, skipLung, skipThin} {
		set := make([]bool, len(s.skipped))
		for i, w := range s.skipped {
			set[i] = w == why
		}
		for _, part := range g.Components(g.Near(set, joinMm), int(leastArcCm2*100/(g.Size[0]*g.Size[1]))) {
			lowX, highX, lowZ, highZ := across, 0, s.grid.NZ, 0
			for _, i := range part {
				x, z := int(i)%across, int(i)/across
				lowX, highX, lowZ, highZ = min(lowX, x), max(highX, x), min(lowZ, z), max(highZ, z)
			}
			arcs = append(arcs, Arc{
				FromClock: clock(lowX), ToClock: clock(highX), FromZMm: round1(s.height(lowZ)), ToZMm: round1(s.height(highZ)),
				Reason: skipReasons[why],
			})
		}
	}
	if all > 0 {
		share = math.Round(100*float64(good)/float64(all)) / 100
	}
	return share, arcs
}

// clock is the place of a ray on a clock seen from the feet, 12 at the front and
// 3 at the left side of the patient.
func clock(x int) float64 {
	c := round1(float64(rayOf(x)) * 12 / rays)
	if c < 0.05 {
		return 12
	}
	return c
}

func round1(v float64) float64 { return math.Round(10*v)/10 + 0 }

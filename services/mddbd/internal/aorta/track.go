package aorta

import (
	"context"
	"math"
	"slices"
	"sort"
)

const (
	// Where the middle of the aorta can lie beside the middle of the column, in
	// mm to the left and to the front.
	trackRight, trackLeft = -45, 60
	trackBack, trackFront = -10, 95
	trackGrid             = 5 // mm between the places a circle is looked for from
	trackPerPlane         = 12
	// trackGain is taken from the score of every circle, so that a line ends
	// where nothing round is left.
	trackGain = 0.42
	// trackGap is the length in mm over which a line goes on without a circle,
	// and trackGapCost what every mm of it costs.
	trackGap     = 20
	trackGapCost = 0.06
	// trackMinMm is the shortest line taken for the aorta: a loop of bowel can be
	// straight and round over less.
	trackMinMm = 60
)

// track finds the vessel: of all round things in front and to the left of the
// column the line that goes on longest and changes least from height to height.
// It runs from the head to the feet, a circle for every height; round is 0
// where a circle is taken from its neighbours.
func (s *survey) track(ctx context.Context) ([]circle, []int, error) {
	line, share := s.column()
	found := make([][]circle, s.n[2])
	err := parallel(ctx, s.n[2], func(z int) {
		if share[z] >= columnBone {
			found[z] = s.circles(z, line[z])
		}
	})
	if err != nil {
		return nil, nil, err
	}
	circles, heights := s.link(found)
	if len(circles) == 0 || float64(len(circles)-1)*s.cell[2] < trackMinMm {
		return nil, nil, refuse(ReasonNotInView, "no tube like the aorta runs along the vertebral column in the scan")
	}
	return circles, heights, nil
}

// circles lists the best round things beside the column at one height.
func (s *survey) circles(z int, column vec) []circle {
	plane := s.plane(z)
	var out []circle
	for front := float64(trackBack); front <= trackFront; front += trackGrid {
		for left := float64(trackRight); left <= trackLeft; left += trackGrid {
			c, ok := s.circleAt(plane, column[0]+left, column[1]-front, circleMin, circleMax)
			if !ok {
				continue
			}
			c.score = c.round * position(c.x-column[0], column[1]-c.y)
			if c.score > trackGain/2 {
				out = append(out, c)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	return distinct(out)
}

// distinct keeps the first circles that differ from each other, up to
// trackPerPlane, in the memory of the list.
func distinct(circles []circle) []circle {
	kept := circles[:0]
	for _, c := range circles {
		same := false
		for _, k := range kept {
			same = same || math.Hypot(c.x-k.x, c.y-k.y) < 3 && math.Abs(c.r-k.r) < 2
		}
		if !same && len(kept) < trackPerPlane {
			kept = append(kept, c)
		}
	}
	return kept
}

// position says how usual a place is for the aorta, 0 to 1. To the right of the
// middle lies the vena cava, and far to the side are the muscles beside the
// column and the kidneys.
func position(left, front float64) float64 {
	p := clamped((left+30)/25, 0, 1) * clamped((55-left)/15, 0, 1)
	return p * clamped((front+10)/20, 0, 1) * clamped((95-front)/20, 0, 1)
}

// linkState is the best line from the head to a circle.
type linkState struct {
	total         float64
	plane, circle int // the one before, plane -1 for none
}

// link joins the circles of neighbouring heights to the line with the highest
// sum of scores less what the changes cost.
func (s *survey) link(found [][]circle) ([]circle, []int) {
	states := make([][]linkState, len(found))
	end, best := linkState{plane: -1}, 0.0
	for i := range found { // from the head to the feet
		z := len(found) - 1 - i
		states[z] = make([]linkState, len(found[z]))
		for j := range found[z] {
			c := &found[z][j]
			now := s.linkAbove(found, states, z, c)
			now.total += (c.score - trackGain) * s.cell[2]
			states[z][j] = now
			if now.total > best {
				best, end = now.total, linkState{plane: z, circle: j}
			}
		}
	}
	return lineTo(end, found, states)
}

// linkAbove is the best line to the circle c at height z from those above it.
func (s *survey) linkAbove(found [][]circle, states [][]linkState, z int, c *circle) linkState {
	reach := max(1, int(trackGap/s.cell[2]))
	now := linkState{plane: -1}
	for up := z + 1; up <= min(z+reach, len(found)-1); up++ {
		gap := float64(up-z) * s.cell[2]
		for k := range found[up] {
			if v := states[up][k].total - change(&found[up][k], c, gap) - trackGapCost*(gap-s.cell[2]); v > now.total {
				now = linkState{v, up, k}
			}
		}
	}
	return now
}

// lineTo lists the circles of the line to its lower end and their heights, from
// the head on, and fills the heights without one from those above and below.
func lineTo(end linkState, found [][]circle, states [][]linkState) (circles []circle, heights []int) {
	for z, j := end.plane, end.circle; z >= 0; {
		c, came := found[z][j], states[z][j]
		circles, heights = append(circles, c), append(heights, z)
		for up := z + 1; up < came.plane; up++ {
			next, t := found[came.plane][came.circle], float64(up-z)/float64(came.plane-z)
			circles = append(circles, circle{x: c.x + t*(next.x-c.x), y: c.y + t*(next.y-c.y), r: c.r + t*(next.r-c.r), hu: c.hu + t*(next.hu-c.hu)})
			heights = append(heights, up)
		}
		z, j = came.plane, came.circle
	}
	slices.Reverse(circles)
	slices.Reverse(heights)
	return circles, heights
}

// change is what it costs to go from a circle to another one gap mm below.
func change(a, b *circle, gap float64) float64 {
	moved := math.Hypot(a.x-b.x, a.y-b.y)
	if moved > 3+1.2*gap {
		return math.Inf(1)
	}
	ratio, hu := math.Log(a.r/b.r), (a.hu-b.hu)/(20+0.25*math.Abs(a.hu))
	return (0.03*moved*moved + 6*ratio*ratio + 0.3*hu*hu) * surveyCellMm / gap * surveyCellMm
}

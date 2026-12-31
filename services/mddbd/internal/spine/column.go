package spine

import (
	"context"
	"math"
	"slices"
)

// The front of a vertebral body in a cross-section is taken as a half ellipse
// before the canal. Its depth and place are searched in these steps.
const (
	bodyCell    = 2
	bodyDepths  = 15 // from bodyDepthMin on
	bodyShifts  = 13 // to both sides of the canal
	bodyDepthMm = 20 // the smallest depth
	bodyWidth   = 1.35
	bodyArc     = 24
)

// wallGap is the distance in mm from the middle of the canal to the back of the
// vertebral bodies, the median along the column.
func wallGap(patches []patch, bone float64) float64 {
	var gaps []float64
	for i := range patches {
		p := &patches[i]
		for r := float64(canalMin); r <= canalMax; r++ {
			if p.at(0, -r) >= bone {
				gaps = append(gaps, r)
				break
			}
		}
	}
	if len(gaps) == 0 {
		return canalMin
	}
	return median(gaps)
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return (sorted[(len(sorted)-1)/2] + sorted[len(sorted)/2]) / 2
}

// bodyScore is the mean drop of density across the front of the ellipse. Both
// a vertebral body and a disc are denser than the fat and muscle before them.
func bodyScore(p *patch, shift, gap, depth float64) float32 {
	y0, a, b := -gap-depth/2, depth/2*bodyWidth, depth/2
	var sum float64
	for i := range bodyArc {
		angle := (float64(i)/(bodyArc-1)*2 - 1) * 100 * math.Pi / 180
		dx, dy := math.Sin(angle), -math.Cos(angle)
		x, y := shift+a*dx, y0+b*dy
		inside := max(p.at(x-dx, y-dy), p.at(x-2*dx, y-2*dy))
		outside := p.at(x+3*dx, y+3*dy)
		sum += clamped(inside, -100, 300) - clamped(outside, -100, 300)
	}
	return float32(sum / bodyArc / 100)
}

// column is the line through the middle of the vertebral bodies.
type column struct {
	// frames are lineMm apart from the head to the feet; up points to the head
	// and front away from the canal.
	frames []frame
	// depth is about that of the vertebral bodies at every frame.
	depth []float64
}

const (
	lineMm = 1
	// lineSmooth evens out the line over about half a vertebra, in mm.
	lineSmooth = 10
	// turnSmooth does so for the direction of the canal.
	turnSmooth = 25
)

// findColumn follows the vertebral bodies in front of the canal.
func (f *field) findColumn(ctx context.Context, canal []Vec, bone float64) (*column, error) {
	patches := make([]patch, len(canal))
	if err := parallel(ctx, len(canal), func(i int) { f.patchAt(&patches[i], canal[i]) }); err != nil {
		return nil, err
	}
	gap := wallGap(patches, bone)
	scores := make([][]float32, len(canal))
	for i := range patches {
		scores[i] = make([]float32, bodyDepths*bodyShifts)
		for state := range scores[i] {
			shift, depth := bodyPlace(state)
			scores[i][state] = bodyScore(&patches[i], shift, gap, depth)
		}
	}
	states := bestPath(scores, gridMoves(bodyDepths, bodyShifts, 0.15))
	var axes [3][]float64
	depths := make([]float64, len(states))
	for i, state := range states {
		shift, depth := bodyPlace(state)
		p := canal[i].plus(Vec{shift, -gap - depth/2, 0})
		for axis := range axes {
			axes[axis] = append(axes[axis], p[axis])
		}
		depths[i] = depth
	}
	for axis := range axes {
		axes[axis] = smoothed(axes[axis], lineSmooth/stepMm)
	}
	line := make([]Vec, len(states))
	for i := range line {
		line[i] = Vec{axes[0][i], axes[1][i], axes[2][i]}
	}
	return newColumn(line, canal, smoothed(depths, lineSmooth/stepMm)), nil
}

func bodyPlace(state int) (shift, depth float64) {
	return float64(state%bodyShifts*bodyCell - (bodyShifts-1)/2*bodyCell), float64(bodyDepthMm + state/bodyShifts*bodyCell)
}

// newColumn places frames at even distances along the line.
func newColumn(line, canal []Vec, depths []float64) *column {
	c := &column{}
	var points []Vec
	next := 0.0
	for i, done := 1, 0.0; i < len(line); i++ {
		step := line[i].minus(line[i-1])
		length := step.length()
		for ; next <= done+length; next += lineMm {
			t := (next - done) / length
			points = append(points, line[i-1].plus(step.times(t)))
			c.depth = append(c.depth, depths[i-1]+t*(depths[i]-depths[i-1]))
		}
		done += length
	}
	turns := make([]float64, len(points))
	for i, p := range points {
		up := points[max(0, i-2)].minus(points[min(len(points)-1, i+2)])
		straight := newFrame(p, up, Vec{0, -1, 0})
		c.frames = append(c.frames, straight)
		u, v, _ := straight.within(crossing(canal, straight))
		turns[i] = math.Atan2(-u, -v)
	}
	// The canal shows how a vertebra is turned about the line.
	for i, turn := range smoothed(turns, turnSmooth/lineMm) {
		straight := c.frames[i]
		front := straight.front.times(math.Cos(turn)).plus(straight.left.times(math.Sin(turn)))
		c.frames[i] = newFrame(straight.origin, straight.up, front)
	}
	return c
}

// crossing is the point of a line that lies closest to the plane of a frame.
func crossing(line []Vec, f frame) Vec {
	best, distance := line[0], math.Inf(1)
	for i, p := range line {
		_, _, h := f.within(p)
		if d := math.Abs(h); d < distance {
			best, distance = p, d
			if i > 0 {
				_, _, before := f.within(line[i-1])
				if before*h < 0 {
					best = p.plus(line[i-1].minus(p).times(h / (h - before)))
				}
			}
		}
	}
	return best
}

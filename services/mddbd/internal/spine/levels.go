package spine

import (
	"context"
	"math"
)

// levels are the discs of the column and the vertebral bodies between them:
// bodies[i] lies between discs[i] and discs[i+1], and is nil when one of the two
// has no clear endplates or what lies between them is no vertebral body.
type levels struct {
	discs  []*disc
	bodies []*body
}

// findLevels separates the column.
func (f *field) findLevels(ctx context.Context, c *column, bone float64) (*levels, error) {
	candidates, err := f.discCandidates(ctx, c)
	if err != nil {
		return nil, err
	}
	l := &levels{}
	for _, i := range chooseDiscs(candidates) {
		l.discs = append(l.discs, &disc{
			frame: c.frames[i].tilted(candidates[i].plane), depth: c.depth[i], width: c.depth[i] * bodyWidth,
		})
	}
	// The second time the size and the place of the bodies are known better.
	for range 2 {
		if err := f.measureLevels(ctx, l, bone); err != nil {
			return nil, err
		}
	}
	l.trim()
	return l, nil
}

func (f *field) measureLevels(ctx context.Context, l *levels, bone float64) error {
	if err := parallel(ctx, len(l.discs), func(i int) { f.findPlates(l.discs[i], bone) }); err != nil {
		return err
	}
	l.bodies = make([]*body, max(0, len(l.discs)-1))
	if err := parallel(ctx, len(l.bodies), func(i int) {
		if above, below := l.discs[i], l.discs[i+1]; above.ok && below.ok {
			if b := f.newBody(above, below); b.plausible() {
				l.bodies[i] = b
			}
		}
	}); err != nil {
		return err
	}
	return parallel(ctx, len(l.discs), func(i int) {
		if l.discs[i].ok {
			f.traceDisc(l.discs[i])
		}
	})
}

// trim takes the discs without clear endplates off the ends of the column. In
// between they stay, so that the levels are counted right.
func (l *levels) trim() {
	for len(l.discs) > 0 && !l.discs[0].ok {
		l.discs, l.bodies = l.discs[1:], l.bodies[min(1, len(l.bodies)):]
	}
	for n := len(l.discs); n > 0 && !l.discs[n-1].ok; n-- {
		l.discs, l.bodies = l.discs[:n-1], l.bodies[:max(0, n-2)]
	}
}

// complete counts the bodies that can be measured.
func (l *levels) complete() int {
	n := 0
	for _, b := range l.bodies {
		if b != nil {
			n++
		}
	}
	return n
}

// Heights in mm, from the endplate into the body, between which the outline
// beside a disc is taken: behind the round edge and before the waist.
const (
	besideFrom = 2.5
	besideTo   = 6
)

// traceDisc finds the outlines of the bodies beside a disc in its frame, and
// moves the frame to the middle between them.
func (f *field) traceDisc(d *disc) {
	for range 2 {
		expected := ellipse(d.width/2, d.depth/2)
		d.upper = f.trace(d.frame, d.above.flat.a+besideFrom, d.above.flat.a+besideTo, expected, 7, 9)
		d.lower = f.trace(d.frame, d.below.flat.a-besideTo, d.below.flat.a-besideFrom, expected, 7, 9)
		mean := func(ray int) float64 { return (d.upper[ray] + d.lower[ray]) / 2 }
		u, v := (mean(left)-mean(right))/2, (mean(front)-mean(back))/2
		d.width, d.depth = mean(left)+mean(right), mean(front)+mean(back)
		d.frame.origin = d.frame.place(u, v, 0)
	}
	d.flatten()
}

// wall is the mean distance from the axis to the outline towards a side.
func (o *outline) wall(side int) float64 {
	const reach = 2
	var sum float64
	for d := -reach; d <= reach; d++ {
		sum += o[(side+d+rays)%rays] * math.Cos(2*math.Pi*float64(d)/rays)
	}
	return sum / (2*reach + 1)
}

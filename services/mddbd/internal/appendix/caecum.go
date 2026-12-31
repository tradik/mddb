package appendix

import (
	"context"
	"math"
	"slices"
	"strings"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/bowel"
	"mddb/internal/cells"
	"mddb/internal/closeup"
)

const (
	// coarseMm is the side of the cells in which the caecum is looked for.
	coarseMm = 2.0
	// asideMm is how far to the right of the middle a place of the caecum lies at
	// least, meanAsideMm how far its content does on average, and rightMm how far
	// the search goes.
	asideMm, meanAsideMm, rightMm = 25, 40, 190
	// frontMm, downMm and upMm enclose where the content is followed, from the parts
	// of the bowel that are known.
	frontMm, downMm, upMm = 60, 110, 60
	// bubblesMm is up to which distance bubbles belong to the same stool, and
	// lumenMm half the least width of the caecum.
	bubblesMm, lumenMm = 6, 6
	// leastCaecumMl is the least content of the caecum.
	leastCaecumMl = 8
	// leastMoreMl is the least content of a part beside it that belongs to it, and
	// besidePartMm how close that lies.
	leastMoreMl, besidePartMm = 3, 14
	// partOfLargest is the least content against that of the largest part. The
	// lowest part of about that size is the caecum, those above it are the
	// ascending colon.
	partOfLargest = 0.4
	// wallMm is about how far the outer side of the caecum lies from its content at
	// most.
	wallMm = 5
)

// The values of Caecum.Basis.
const (
	// BasisLarge: the bowel analysis found a part like large bowel there.
	BasisLarge = "largeBowelLike"
	// BasisUndetermined: it found a part of undetermined class there.
	BasisUndetermined = "undetermined"
)

// caecum is the widest part of the bowel with gas or stool in the lower right.
type caecum struct {
	lowest Vec
	basis  string
	ml     float64
	// inside are the cells of content that belong to it.
	content *closeup.View
	inside  []bool
}

// middleOf is the x of the middle of the body: that of the vertebrae, or else of
// the scanned field.
func (in *Input) middleOf(g *trunk.Geometry) float64 {
	if in.Spine != nil && len(in.Spine.Centreline) > 0 {
		sum := 0.0
		for i := range in.Spine.Centreline {
			sum += in.Spine.Centreline[i].Mm[0]
		}
		return sum / float64(len(in.Spine.Centreline))
	}
	low, high := g.Ends()
	return (low[0] + high[0]) / 2
}

// seed is a place of the bowel that may lie in the caecum.
type seed struct {
	at    Vec
	large bool
}

// seeds are the places in the lower right where the bowel was followed.
func (in *Input) seeds(middle float64) []seed {
	if in.Bowel == nil {
		return nil
	}
	var out []seed
	for i := range in.Bowel.Segments {
		s := &in.Bowel.Segments[i]
		if s.Class != bowel.ClassLarge && s.Class != bowel.ClassUndetermined {
			continue
		}
		for k := range s.Centreline {
			if p := s.Centreline[k].Place.Mm; p[0] < middle-asideMm && p[2] < in.Bowel.Divide.ZMm {
				out = append(out, seed{p, s.Class == bowel.ClassLarge})
			}
		}
	}
	return out
}

// around encloses where the content is followed.
func around(all []seed, middle float64) (low, high Vec) {
	inf := math.Inf(1)
	low, high = Vec{middle - rightMm, inf, inf}, Vec{middle, -inf, -inf}
	for _, s := range all {
		low[1], high[1] = min(low[1], s.at[1]-frontMm), max(high[1], s.at[1]+frontMm)
		low[2], high[2] = min(low[2], s.at[2]-downMm), max(high[2], s.at[2]+upMm)
	}
	return low, high
}

// contents are the wide parts of the bowel with gas or with stool that holds gas:
// the bubbles in it are taken together.
func contents(g *cells.Grid, hu []int16) []bool {
	gas := make([]bool, len(hu))
	for i, v := range hu {
		gas[i] = v < gasHu
	}
	return trunk.Open(g, g.Close(gas, bubblesMm), lumenMm)
}

// findCaecum takes the lowest of the wide parts of the bowel in the lower right that
// the bowel analysis reached, nil without one.
func (in *Input) findCaecum(ctx context.Context, g *trunk.Geometry, all []seed, middle float64) (*caecum, error) {
	if len(all) == 0 {
		return nil, nil
	}
	low, high := around(all, middle)
	view, err := closeup.New(ctx, in.Series, g, low, high, coarseMm)
	if err != nil {
		return nil, err
	}
	known := make([]uint8, view.Grid.Count())
	for _, s := range all {
		if i, ok := view.Cell(s.at); ok {
			known[i] = 1
			if s.large {
				known[i] = 2
			}
		}
	}
	set := contents(&view.Grid, view.Hu)
	ml := view.Grid.CellVolume() / 1000
	var parts [][]int32 // that may belong to it
	var reached []*caecum
	largest := 0.0
	for _, part := range view.Grid.Components(set, int(leastMoreMl/ml)) {
		best, side, atEdge := uint8(0), 0.0, false
		for _, i := range part {
			best, atEdge = max(best, known[i]), atEdge || view.AtEdge(int(i), 0)
			side += view.Place(int(i))[0] / float64(len(part))
		}
		if side > middle-meanAsideMm || atEdge && best == 0 { // the last is the air around the body
			continue
		}
		parts = append(parts, part)
		if size := float64(len(part)) * ml; best > 0 && size >= leastCaecumMl {
			c := &caecum{content: view, basis: BasisUndetermined, ml: size, lowest: view.Place(int(slices.Min(part))), inside: view.Grid.SetOf(part)}
			if best == 2 {
				c.basis = BasisLarge
			}
			reached, largest = append(reached, c), max(largest, size)
		}
	}
	var out *caecum
	for _, c := range reached {
		if c.ml >= partOfLargest*largest && (out == nil || c.lowest[2] < out.lowest[2]) {
			out = c
		}
	}
	if out != nil {
		out.join(parts)
	}
	return out, ctx.Err()
}

// join adds the parts close by, between which there is stool without bubbles, and
// finds the lowest place.
func (c *caecum) join(parts [][]int32) {
	g := &c.content.Grid
	for more := true; more; {
		more = false
		near := g.Near(c.inside, besidePartMm)
		for _, part := range parts {
			if c.inside[part[0]] || !slices.ContainsFunc(part, func(i int32) bool { return near[i] }) {
				continue
			}
			more = true
			for _, i := range part {
				c.inside[i] = true
			}
		}
	}
	count := 0
	for i, in := range c.inside {
		if in {
			if count == 0 { // the cells run upwards
				c.lowest = c.content.Place(i)
			}
			count++
		}
	}
	c.ml = float64(count) * g.CellVolume() / 1000
}

// holds reports whether a place lies in the content of the caecum.
func (c *caecum) holds(p Vec) bool {
	i, ok := c.content.Cell(p)
	return ok && c.inside[i]
}

// inletMm is the height of the upper end of the sacrum, where the true pelvis
// begins; ok is false when it is not known.
func (in *Input) inletMm() (z float64, ok bool) {
	if in.Spine == nil || !in.Spine.LabelsCertain {
		return 0, false
	}
	for i := range in.Spine.Vertebrae {
		if v := &in.Spine.Vertebrae[i]; strings.EqualFold(v.Label, "L5") {
			// Half a vertebra and a disc below its middle.
			return v.Centre.Mm[2] - v.Heights.PosteriorMm/2 - 10, true
		}
	}
	return 0, false
}

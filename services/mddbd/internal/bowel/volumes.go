package bowel

import (
	"mddb/internal/bodycomp/measured"
)

// tally counts cells and how many more or fewer another threshold would give.
type tally struct{ n, minus, plus int }

func (t *tally) join(o tally) { t.n, t.minus, t.plus = t.n+o.n, t.minus+o.minus, t.plus+o.plus }

const kinds = int(dense) + 1

// besideOf is the kind of content that borders on a cell: for a cell that is none,
// the content beside it, and for content without gas its own kind where it ends.
// It is other when nothing borders.
func (c *scene) besideOf(i int, what uint8) uint8 {
	beside := other
	c.grid.Neighbours(i, func(j int) {
		switch {
		case what == other && c.what[j] >= gas:
			beside = c.what[j]
		case what > gas && c.what[j] == other:
			beside = what
		}
	})
	return beside
}

// add counts a cell of a kind with what borders on it.
func (c *scene) add(q *[kinds]tally, i int, what, beside uint8) {
	switch {
	case what == gas:
		q[gas].n++
		if c.hu[i] >= gasHu-edgeSpreadHu {
			q[gas].minus++
		}
	case what == other && beside == gas:
		if c.hu[i] < gasHu+edgeSpreadHu {
			q[gas].plus++
		}
	case what == other:
		q[beside].plus++
	default:
		q[what].n++
		if beside != other {
			q[what].minus++
		}
	}
}

// contents measures what lies in the lumen, for the whole and for every part.
func (c *scene) contents() (all Contents, parts []RegionContents) {
	var counts [4][kinds]tally
	names := [4]string{QuadrantUpperLeft, QuadrantUpperRight, QuadrantLowerLeft, QuadrantLowerRight}
	number := map[string]int{}
	for i, name := range names {
		number[name] = i
	}
	for i, what := range c.what {
		if what < gas && what != other {
			continue
		}
		beside := c.besideOf(i, what)
		if what == other && beside == other {
			continue
		}
		c.add(&counts[number[c.quadrant(c.place(i))]], i, what, beside)
	}
	sum := func(of ...int) Contents {
		var t [kinds]tally
		for _, i := range of {
			for k := range t {
				t[k].join(counts[i][k])
			}
		}
		return c.contentsOf(&t)
	}
	parts = []RegionContents{
		{RegionUpper, sum(0, 1)}, {RegionLower, sum(2, 3)}, {RegionLeft, sum(0, 2)}, {RegionRight, sum(1, 3)},
	}
	for i, name := range names {
		parts = append(parts, RegionContents{name, sum(i)})
	}
	return sum(0, 1, 2, 3), parts
}

func (c *scene) contentsOf(t *[kinds]tally) Contents {
	value := func(basis string, share float64, of ...tally) Value {
		var sum tally
		for _, one := range of {
			sum.join(one)
		}
		return measured.New(c.ml(sum.n), 1, measured.Source{Basis: basis, Minus: share * c.ml(sum.minus), Plus: share * c.ml(sum.plus)}).NotBelow(0)
	}
	const half = 0.5
	return Contents{
		GasMl:      value(basisThreshold, 1, t[gas]),
		FluidMl:    value(basisContent, 1, t[fluid]),
		DenseMl:    value(basisContent, half, t[stool], t[dense]),
		StoolMl:    value(basisContent, 1, t[stool]),
		ContrastMl: value(basisBorder, half, t[dense]),
	}
}

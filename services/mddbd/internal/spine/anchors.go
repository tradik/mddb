package spine

// Vertebrae get their names from an anchor: the lowest pair of ribs belongs to
// the 12th thoracic vertebra, and the sacrum follows the 5th lumbar one.

const (
	ribZone  = 26   // mm from the middle of the column where ribs are parted from it
	ribStart = 34   // up to where they are looked for beside a vertebra
	ribLong  = 60   // mm from the middle that a rib reaches and no lumbar process does
	ribShort = 52   // up to here it is a process of the vertebra
	ribSoft  = 110  // HU above soft tissue in the averaged cells
	ribFront = 5    // mm before the middle of the body where ribs may start
	ribBack  = 50   // the same behind it
	lungMax  = -600 // HU
)

// ribReach is how far from the middle of the column the bone goes that begins
// beside a vertebra, on the side x > 0 (sign 1) or x < 0.
func (s *survey) ribReach(c *column, b *body, sign float64) float64 {
	line := make([]float64, s.n[2]) // the x of the column by height
	points := make([]Vec, len(c.frames))
	for i, f := range c.frames {
		points[i] = f.origin
	}
	for z := range line {
		line[z] = along(points, s.origin[2]+float64(z)*s.cell[2])[0]
	}
	side := func(x, z int) float64 { return sign * (s.origin[0] + float64(x)*s.cell[0] - line[z]) }
	seen := map[int]bool{}
	var queue [][3]int
	visit := func(x, y, z int) {
		if x < 0 || y < 0 || z < 0 || x >= s.n[0] || y >= s.n[1] || z >= s.n[2] || side(x, z) < ribZone {
			return
		}
		if i := s.index(x, y, z); !seen[i] && float64(s.values[i]) >= s.soft+ribSoft {
			seen[i] = true
			queue = append(queue, [3]int{x, y, z})
		}
	}
	at := b.frame.origin
	half := (b.top.flat.a - b.bottom.flat.a) / 2
	for z := range s.n[2] {
		if h := s.origin[2] + float64(z)*s.cell[2] - at[2]; h < -half/2 || h > half+3 {
			continue
		}
		for y := range s.n[1] {
			if d := s.origin[1] + float64(y)*s.cell[1] - at[1]; d < -ribFront || d > ribBack {
				continue
			}
			for x := range s.n[0] {
				if side(x, z) <= ribStart {
					visit(x, y, z)
				}
			}
		}
	}
	reach := 0.0
	for next := 0; next < len(queue) && reach < ribLong; next++ {
		x, y, z := queue[next][0], queue[next][1], queue[next][2]
		reach = max(reach, side(x, z))
		for d := range 27 {
			visit(x+d%3-1, y+d/3%3-1, z+d/9-1)
		}
	}
	return reach
}

// lungsBeside reports whether lung lies on both sides of a body.
func (s *survey) lungsBeside(b *body) bool {
	for _, sign := range [2]float64{1, -1} {
		found := 0
		for u := 30.0; u <= 90; u += 5 {
			for v := -30.0; v <= 30; v += 5 {
				if s.at(b.frame.origin.plus(Vec{sign * u, v, 0})) <= lungMax {
					found++
				}
			}
		}
		if found < 20 {
			return false
		}
	}
	return true
}

// lowestRibs is the index of the last body with ribs, -1 when that is not clear:
// the ribs have to be there on both sides, at the body above as well, and end
// between two complete bodies, with lung in view.
func (s *survey) lowestRibs(c *column, l *levels) int {
	last, lungs := -1, false
	for i, b := range l.bodies {
		if b == nil {
			return -1
		}
		lungs = lungs || s.lungsBeside(b)
		one, other := s.ribReach(c, b, 1), s.ribReach(c, b, -1)
		switch {
		case one >= ribLong && other >= ribLong:
			last = i
		case one <= ribShort && other <= ribShort:
			if last < 1 || !lungs {
				return -1
			}
			return last
		default:
			return -1
		}
	}
	return -1
}

const (
	alaFrom, alaTo   = 32, 50 // mm to the side
	alaBack, alaFore = 8, 12
	alaDown          = 20
	alaSoft          = 60 // HU above soft tissue
	alaPart          = 0.25
)

// sacrumBelow reports whether the vertebra below a disc is the first of the
// sacrum: bone goes on to both sides of it where muscle lies beside a lumbar
// vertebra.
func (f *field) sacrumBelow(d *disc, soft float64) bool {
	for _, sign := range [2]float64{1, -1} {
		var bone, n float64
		for u := float64(alaFrom); u <= alaTo; u += 2 {
			for v := -float64(alaBack); v <= alaFore; v += 2 {
				for h := 4.0; h <= alaDown; h += 2 {
					n++
					if f.at(d.frame.place(sign*u, v, d.below.flat.a-h)) >= soft+alaSoft {
						bone++
					}
				}
			}
		}
		if bone < alaPart*n {
			return false
		}
	}
	return true
}

// name gives the vertebrae their labels. Discs below the first sacral vertebra
// are remnants inside the sacrum and are taken away.
func (l *levels) name(f *field, s *survey, c *column) names {
	sacrum := -1 // the disc above it
	for i, d := range l.discs {
		if d.ok && f.sacrumBelow(d, s.soft) {
			sacrum = i
			break
		}
	}
	if sacrum >= 0 {
		l.discs, l.bodies = l.discs[:sacrum+1], l.bodies[:sacrum]
	}
	ribs := s.lowestRibs(c, l)
	return nameLevels(ribs, sacrum, len(l.discs))
}

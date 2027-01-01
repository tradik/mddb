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

// ribSearch follows the bone that begins beside a vertebra, on the side x > 0
// (sign 1) or x < 0.
type ribSearch struct {
	*survey
	line  []float64 // the x of the column by height
	sign  float64
	seen  map[int]bool
	queue [][3]int
}

func (s *survey) newRibSearch(c *column, sign float64) *ribSearch {
	r := &ribSearch{survey: s, line: make([]float64, s.n[2]), sign: sign, seen: map[int]bool{}}
	points := make([]Vec, len(c.frames))
	for i, f := range c.frames {
		points[i] = f.origin
	}
	for z := range r.line {
		r.line[z] = along(points, s.origin[2]+float64(z)*s.cell[2])[0]
	}
	return r
}

// side is how far a cell lies beside the middle of the column.
func (r *ribSearch) side(x, z int) float64 {
	return r.sign * (r.origin[0] + float64(x)*r.cell[0] - r.line[z])
}

// visit adds a cell of bone beside the column to the queue.
func (r *ribSearch) visit(x, y, z int) {
	if x < 0 || y < 0 || z < 0 || x >= r.n[0] || y >= r.n[1] || z >= r.n[2] || r.side(x, z) < ribZone {
		return
	}
	if i := r.index(x, y, z); !r.seen[i] && float64(r.values[i]) >= r.soft+ribSoft {
		r.seen[i] = true
		r.queue = append(r.queue, [3]int{x, y, z})
	}
}

// begin visits the cells beside a vertebra where a rib may start.
func (r *ribSearch) begin(b *body) {
	at := b.frame.origin
	half := (b.top.flat.a - b.bottom.flat.a) / 2
	for z := range r.n[2] {
		if h := r.origin[2] + float64(z)*r.cell[2] - at[2]; h < -half/2 || h > half+3 {
			continue
		}
		for y := range r.n[1] {
			if d := r.origin[1] + float64(y)*r.cell[1] - at[1]; d >= -ribFront && d <= ribBack {
				r.beginRow(y, z)
			}
		}
	}
}

// beginRow visits the cells of a row that lie close beside the column.
func (r *ribSearch) beginRow(y, z int) {
	for x := range r.n[0] {
		if r.side(x, z) <= ribStart {
			r.visit(x, y, z)
		}
	}
}

// ribReach is how far from the middle of the column the bone goes that begins
// beside a vertebra, on the side x > 0 (sign 1) or x < 0.
func (s *survey) ribReach(c *column, b *body, sign float64) float64 {
	r := s.newRibSearch(c, sign)
	r.begin(b)
	reach := 0.0
	for next := 0; next < len(r.queue) && reach < ribLong; next++ {
		x, y, z := r.queue[next][0], r.queue[next][1], r.queue[next][2]
		reach = max(reach, r.side(x, z))
		for d := range 27 {
			r.visit(x+d%3-1, y+d/3%3-1, z+d/9-1)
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
	return f.alaBeside(d, soft, 1) && f.alaBeside(d, soft, -1)
}

// alaBeside reports whether there is bone beside the vertebra below a disc, on one
// side.
func (f *field) alaBeside(d *disc, soft, sign float64) bool {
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
	return bone >= alaPart*n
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

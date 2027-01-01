package entheses

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
)

// region says where a site is looked for, by the way from the femoral head: outwards,
// to the back and upwards, each from and to.
type region struct {
	name          string
	out, back, up [2]float64
	// along is the direction in which the site lies foremost, in the same axes, and
	// deep how far behind the foremost place it reaches.
	along Vec
	deep  float64
}

// regions are for adults. The heads are found to about 10 mm.
var regions = []region{
	{SiteSuperiorSpine, [2]float64{-15, 45}, [2]float64{-80, 20}, [2]float64{55, 115}, Vec{0, -1, -0.2}, 7},
	{SiteInferiorSpine, [2]float64{-15, 30}, [2]float64{-60, 5}, [2]float64{20, 50}, Vec{0, -1, 0}, 5},
	{SiteIschium, [2]float64{-65, -12}, [2]float64{5, 100}, [2]float64{-75, -10}, Vec{0, 0.8, -0.6}, 10},
	{SiteGreaterTrochanter, [2]float64{25, 80}, [2]float64{-40, 60}, [2]float64{-50, 25}, Vec{1, 0, 0}, 12},
	{SiteLesserTrochanter, [2]float64{-15, 25}, [2]float64{0, 60}, [2]float64{-78, -35}, Vec{-0.8, 0.6, 0}, 4},
}

const (
	// crestAside is how far from the middle the iliac crest is looked for, so that
	// the sacrum is left out, and crestUp how far above the head.
	crestAside, crestUp = 60, 85
	// crestMm is how far to the sides, and crestDeep how far down, a place on the
	// crest may lie from a higher one.
	crestMm, crestDeep = 12, 6
	// symphysisMm is how far to the side the tendons at the pubic symphysis reach,
	// symphysisDown how far below its upper border, and symphysisDeep to the back.
	symphysisMm, symphysisDown, symphysisDeep = 18, 40, 12
	// leastMarks is the number of cells a site needs to be found.
	leastMarks = 3
	// The course of the iliopsoas tendon passes in front of the hip joint.
	tendonIn, tendonFront = 6, 30
	// tendonStep is the distance of the marks along it.
	tendonStep = 4
)

// surface lists the cells of bone with one beside them that is none.
func (s *scene) surface() []int32 {
	var out []int32
	for i, in := range s.bone {
		if !in {
			continue
		}
		border := false
		s.Grid.Neighbours(i, func(j int) { border = border || !s.bone[j] })
		if border {
			out = append(out, int32(i)) // #nosec G115 -- a cell of the grid
		}
	}
	return out
}

// ofFemur keeps the surface of the femur below its neck, where the ischium beside it
// is no longer connected with it.
func (s *scene) ofFemur(surface []int32, up float64) []int32 {
	low := make([]bool, len(s.bone))
	for i, in := range s.bone {
		_, _, above := s.from(s.Place(i))
		low[i] = in && above <= up
	}
	femur, most := map[int32]bool{}, math.Inf(-1)
	for _, part := range s.Grid.Components(low, 1) {
		for _, i := range part {
			if out, _, _ := s.from(s.Place(int(i))); out > most {
				clear(femur)
				for _, k := range part {
					femur[k] = true
				}
				most = out
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(surface), func(i int32) bool { return !femur[i] })
}

// foremost are the places in a region that lie farthest along its direction.
func (s *scene) foremost(r *region, surface []int32) []Vec {
	most := math.Inf(-1)
	var all []Vec
	var at []float64
	for _, i := range surface {
		p := s.Place(int(i))
		out, back, up := s.from(p)
		if out < r.out[0] || out > r.out[1] || back < r.back[0] || back > r.back[1] || up < r.up[0] || up > r.up[1] {
			continue
		}
		score := trunk.Dot(Vec{out, back, up}, r.along)
		all, at, most = append(all, p), append(at, score), max(most, score)
	}
	var marks []Vec
	for k, p := range all {
		if at[k] >= most-r.deep {
			marks = append(marks, p)
		}
	}
	return marks
}

// upright is a line of cells from the feet to the head.
type upright struct{ x, y int }

// isHighest reports whether no place around one on the crest lies clearly higher.
// tops are the highest places of bone, and reach is in cells.
func isHighest(tops map[upright]Vec, at upright, p Vec, reach int) bool {
	for dx := -reach; dx <= reach; dx += 2 {
		for dy := -reach; dy <= reach; dy += 2 {
			if q, ok := tops[upright{at.x + dx, at.y + dy}]; ok && q[2] > p[2]+crestDeep {
				return false
			}
		}
	}
	return true
}

// crest are the highest places of the iliac wing.
func (s *scene) crest(surface []int32) []Vec {
	tops := map[upright]Vec{}
	for _, i := range surface {
		p := s.Place(int(i))
		if _, _, up := s.from(p); up < crestUp || s.aside(p) < crestAside {
			continue
		}
		x, y, _ := s.Grid.Place(int(i))
		tops[upright{x, y}] = p // the cells run upwards
	}
	var marks []Vec
	reach := int(crestMm / s.mm)
	for at, p := range tops {
		if isHighest(tops, at, p, reach) {
			marks = append(marks, p)
		}
	}
	slices.SortFunc(marks, func(a, b Vec) int { return slices.Compare(a[:], b[:]) }) // a map has no order
	return marks
}

// symphysis are the front of the pubic bones beside the middle.
func (s *scene) symphysis(surface []int32) []Vec {
	front := math.Inf(1)
	var all []Vec
	for _, i := range surface {
		p := s.Place(int(i))
		if math.Abs(p[0]-s.pelvis.Middle) > symphysisMm || p[1] > s.head[1] || p[2] > s.pelvis.PubisTop+s.mm || p[2] < s.pelvis.PubisTop-symphysisDown {
			continue
		}
		all, front = append(all, p), min(front, p[1])
	}
	return slices.DeleteFunc(all, func(p Vec) bool { return p[1] > front+symphysisDeep })
}

// tendon is the course of the iliopsoas from the pelvic brim over the hip joint to
// the lesser trochanter.
func (s *scene) tendon(lesser []Vec) []Vec {
	if len(lesser) == 0 {
		return nil
	}
	at := func(in, front, up float64) Vec {
		return Vec{s.head[0] - s.out*in, s.head[1] - front, s.head[2] + up}
	}
	line := []Vec{at(2*tendonIn, tendonFront, 45), at(tendonIn, tendonFront+5, 0), at(tendonIn, tendonFront-10, -25), centreOf(lesser)}
	var marks []Vec
	for i := 1; i < len(line); i++ {
		way := trunk.Minus(line[i], line[i-1])
		n := int(trunk.Length(way)/tendonStep) + 1
		for k := range n {
			marks = append(marks, trunk.Along(line[i-1], way, float64(k)/float64(n)))
		}
	}
	return marks
}

func centreOf(marks []Vec) Vec {
	sum := Vec{}
	for _, p := range marks {
		sum = trunk.Along(sum, p, 1/float64(len(marks)))
	}
	return sum
}

// siteAt makes a site from its marks. shown says whether the scan reaches it.
func (s *scene) siteAt(name, side string, marks []Vec, shown bool) Site {
	site := Site{Name: name, Side: side, Assessed: true, marks: marks}
	if len(marks) < leastMarks {
		site.Assessed, site.Reason, site.marks = false, reasonSiteNotFound, nil
	} else {
		site.Place = new(s.Where(middleMark(marks)))
	}
	if !shown {
		site.Assessed, site.Reason = false, reasonSiteOutside
	}
	return site
}

// middleMark is the mark closest to the middle of all, as the middle of a bent site
// lies off the bone.
func middleMark(marks []Vec) Vec {
	middle := centreOf(marks)
	near := marks[0]
	for _, p := range marks {
		if trunk.Length(trunk.Minus(p, middle)) < trunk.Length(trunk.Minus(near, middle)) {
			near = p
		}
	}
	return near
}

// sites finds the sites of a side. The symphysis is listed with the right side.
func (s *scene) sites() []Site {
	surface := s.surface()
	low, high := s.Ends()
	highest := math.Inf(-1)
	crest := s.crest(surface)
	for _, p := range crest {
		highest = max(highest, p[2])
	}
	out := []Site{s.siteAt(SiteIliacCrest, s.sideName(), crest, highest < high[2]-2*s.mm)}
	var lesser []Vec
	for i := range regions {
		r := &regions[i]
		of := surface
		if r.name == SiteLesserTrochanter {
			of = s.ofFemur(surface, r.up[1])
		}
		marks := s.foremost(r, of)
		shown := s.head[2]+r.up[0]+20 >= low[2] // the regions are larger than the sites
		if r.name == SiteLesserTrochanter && shown {
			lesser = marks
		}
		out = append(out, s.siteAt(r.name, s.sideName(), marks, shown))
	}
	out = append(out, s.siteAt(SiteIliopsoasTendon, s.sideName(), s.tendon(lesser), len(lesser) > 0))
	if s.side == 0 {
		out = append(out, s.siteAt(SiteSymphysis, SideMiddle, s.symphysis(surface), s.pelvis.PubisTop-symphysisDown >= low[2]))
	}
	return out
}

// nearest is the assessed site next to a place.
func nearest(sites []Site, p Vec) (site *Site, mm float64) {
	mm = math.Inf(1)
	for i := range sites {
		if !sites[i].Assessed {
			continue
		}
		for _, m := range sites[i].marks {
			if d := trunk.Length(trunk.Minus(p, m)); d < mm {
				site, mm = &sites[i], d
			}
		}
	}
	return site, mm
}

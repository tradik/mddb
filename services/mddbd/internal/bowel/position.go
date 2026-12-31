package bowel

import (
	"math"
	"strings"

	"mddb/internal/spine"
	"mddb/internal/wall"
)

// Divide is the height that separates the upper from the lower quadrants.
type Divide struct {
	Basis string  `json:"basis"`
	ZMm   float64 `json:"zMm"`
}

// divideOf takes the umbilicus or the space between L3 and L4.
func divideOf(r *ring, s *spine.Spine, w *wall.Wall) Divide {
	if w != nil && w.Umbilicus != nil {
		return Divide{DivideByUmbilicus, w.Umbilicus.Centre.Mm[2]}
	}
	if s != nil && s.LabelsCertain {
		upper, lower := math.NaN(), math.NaN()
		for i := range s.Vertebrae {
			switch v := &s.Vertebrae[i]; strings.ToUpper(v.Label) {
			case "L3":
				upper = v.Centre.Mm[2]
			case "L4":
				lower = v.Centre.Mm[2]
			}
		}
		if at := (upper + lower) / 2; !math.IsNaN(at) {
			return Divide{DivideByVertebrae, round1(at)}
		}
	}
	low, high := r.corners()
	return Divide{DivideByScan, round1((low[2] + high[2]) / 2)}
}

// quadrant names the part of the abdomen a place lies in, left and right being
// those of the patient.
func (c *scene) quadrant(p Vec) string {
	x, _ := c.column.at(p[2])
	upper, left := p[2] >= c.divide.ZMm, p[0] >= x
	switch {
	case upper && left:
		return QuadrantUpperLeft
	case upper:
		return QuadrantUpperRight
	case left:
		return QuadrantLowerLeft
	default:
		return QuadrantLowerRight
	}
}

// spot is where a place lies relative to the borders of the abdomen.
type spot struct {
	// aside is 0 at the column, 1 at the side wall on the left and -1 on the right.
	aside float64
	// frontMm and wallMm are the distances to the front wall and to the next wall.
	frontMm, wallMm float64
	// pelvic: the hip bones lie on both sides.
	pelvic bool
	// toColumnMm is how far in front of the column the place lies, and besideMm
	// how far beside it.
	toColumnMm, besideMm float64
}

const (
	leftRay, rightRay = rays / 4, 3 * rays / 4
	// hipMm is how much thicker than the muscle layer hip bone and muscles are.
	hipMm = 24
)

func (c *scene) spotOf(p Vec) (s spot, ok bool) {
	z, ok := c.ring.plane(p[2])
	if !ok {
		return s, false
	}
	inner, outer := &c.ring.inner[z], &c.ring.outer[z]
	middle := c.ring.centre[z]
	x, front := c.column.at(p[2])
	s.besideMm, s.toColumnMm = p[0]-x, front-p[1]
	half := max(1, middle[0]+inner[leftRay]-x)
	if s.besideMm < 0 {
		half = max(1, x-middle[0]+inner[rightRay])
	}
	s.aside = s.besideMm / half
	s.frontMm = p[1] - (middle[1] - inner[0])
	s.wallMm, _, _ = c.ring.depth(p)
	s.pelvic = outer[leftRay]-inner[leftRay] >= hipMm && outer[rightRay]-inner[rightRay] >= hipMm
	return s, true
}

const (
	// besideColumnMm and behindMm enclose the part of the retroperitoneum without
	// bowel: beside the vertebrae, and behind the kidneys.
	besideColumnMm = 45
	behindMm       = 25
)

// retroperitoneal reports whether a place lies where no bowel does.
func (s *spot) retroperitoneal() bool {
	return !s.pelvic && (math.Abs(s.besideMm) <= besideColumnMm && s.toColumnMm < 0 || s.toColumnMm < -behindMm)
}

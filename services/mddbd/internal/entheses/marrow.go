package entheses

import (
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
)

const (
	// acrossBoneMm is how far from a place in the marrow the outline of the bone is
	// looked for; the upper thigh bone is at most about twice as wide.
	acrossBoneMm = 40
	// enclosedShare is the part of the directions in which bone lies around a place in
	// the marrow. A thin outline has gaps, and beside a bone at most about half of the
	// directions meet it.
	enclosedShare = 0.8
	// marrowSide is the part of the places beside a thin piece of the outline that lies
	// in the marrow, and mostLooks how many of them are looked at.
	marrowSide, mostLooks = 0.2, 200
	// alongMm is the length from which dense tissue that runs along a bone is the bone
	// itself.
	alongMm = 30
)

// directions lead to the neighbours of a cell, evenly enough around a place.
var directions = func() (out []Vec) {
	for z := -1.0; z <= 1; z++ {
		for y := -1.0; y <= 1; y++ {
			for x := -1.0; x <= 1; x++ {
				if d := (Vec{x, y, z}); d != (Vec{}) {
					out = append(out, trunk.Along(Vec{}, d, 1/trunk.Length(d)))
				}
			}
		}
	}
	return out
}()

// inMarrow reports whether a place lies inside the outline of a bone.
func (s *scene) inMarrow(p Vec) bool {
	met := 0
	for _, d := range directions {
		if s.meetsBone(p, d) {
			met++
		}
	}
	return float64(met) >= enclosedShare*float64(len(directions))
}

func (s *scene) meetsBone(p, d Vec) bool {
	for at := s.mm; at <= acrossBoneMm; at += s.mm / 2 {
		i, ok := s.Cell(trunk.Along(p, d, at))
		if !ok {
			return false
		}
		if s.bone[i] {
			return true
		}
	}
	return false
}

// isOutline reports whether a thin part of a bone has the marrow on one side, as the
// wall of a bone has. An outgrowth has soft tissue around it.
func (s *scene) isOutline(part []int32) bool {
	var beside []int
	for _, i := range part {
		closeup.Around(&s.Grid, int(i), func(j int, _ float64) {
			if !s.bone[j] {
				beside = append(beside, j)
			}
		})
	}
	looks, inside := 0, 0
	for at := 0; at < len(beside); at += 1 + len(beside)/mostLooks {
		looks++
		if s.inMarrow(s.Place(beside[at])) {
			inside++
		}
	}
	return inside > 0 && float64(inside) >= marrowSide*float64(looks)
}

// runsAlong reports whether a long part follows a bone: it stays much closer to it
// than it is long. away are the squared distances from the bone.
func runsAlong(part []int32, longMm float64, away []float32) bool {
	farthest := 0.0
	for _, i := range part {
		farthest = max(farthest, math.Sqrt(float64(away[i])))
	}
	return longMm >= alongMm && farthest < longMm/2
}

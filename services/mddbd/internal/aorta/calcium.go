package aorta

import (
	"fmt"
	"math"

	"mddb/internal/segment"
)

const (
	// scoreSliceMm is the slice thickness the score was defined with, and the
	// largest one it is given for.
	scoreSliceMm = 3.0
	// scoreNoise is the largest noise in HU: above it single voxels of blood pass
	// the threshold of 130 HU.
	scoreNoise = 30
	axialLean  = 0.985 // cosine of the angle of the slices to the feet, 10 degrees
)

// keep takes the spots of one slice that are large enough.
func (t *tube) keep(slice int, spots []spot, voxelMm3, pixelMm2 float64) {
	groups(spots, t.threshold-t.step, pixelMm2, func(s spot, _ bool) { t.amounts[s.section].most += voxelMm3 })
	groups(spots, t.threshold+t.step, pixelMm2, func(s spot, _ bool) { t.amounts[s.section].least += voxelMm3 })
	t.score += groups(spots, t.threshold, pixelMm2, func(s spot, atEdge bool) {
		t.calcium.Add(slice, segment.Run{Row: s.row, Start: s.column, End: s.column + 1})
		t.beside[s.section][s.ray] = true
		t.amounts[s.section].volume += voxelMm3
		if atEdge {
			t.amounts[s.section].edge += voxelMm3
		}
	})
}

// groups visits the voxels from a threshold on that lie in a large enough spot
// of a slice, and gives the score of the spots. Voxels that share a corner are
// one spot.
func groups(spots []spot, threshold, pixelMm2 float64, visit func(s spot, atEdge bool)) (score float64) {
	at := make(map[[2]int]int, len(spots))
	for i, s := range spots {
		if s.value >= threshold {
			at[[2]int{s.row, s.column}] = i
		}
	}
	seen := make([]bool, len(spots))
	for i := range spots {
		if seen[i] || spots[i].value < threshold {
			continue
		}
		group, neighbours := groupAround(spots, at, seen, i)
		area := float64(len(group)) * pixelMm2
		if area < calciumMm2 || len(group) < 2 {
			continue
		}
		highest := 0.0
		for k, j := range group {
			highest = max(highest, spots[j].value)
			visit(spots[j], neighbours[k] < 9)
		}
		// 1 from 130 HU, 2 from 200, 3 from 300 and 4 from 400 HU.
		score += area * clamped(math.Floor(highest/100), 1, 4)
	}
	return score
}

// groupAround lists the voxels connected with the first one and marks them as
// seen. neighbours are for each of them the number of voxels in at, the numbers of
// the voxels by row and column, that touch it, itself included.
func groupAround(spots []spot, at map[[2]int]int, seen []bool, first int) (group, neighbours []int) {
	seen[first] = true
	group = []int{first}
	for next := 0; next < len(group); next++ {
		s, beside := spots[group[next]], 0
		for d := range 9 {
			j, ok := at[[2]int{s.row + d/3 - 1, s.column + d%3 - 1}]
			if !ok {
				continue
			}
			beside++
			if !seen[j] {
				seen[j] = true
				group = append(group, j)
			}
		}
		neighbours = append(neighbours, beside)
	}
	return group, neighbours
}

// plus adds up the calcium of cross-sections.
func (a amount) plus(b amount) amount {
	return amount{a.volume + b.volume, a.least + b.least, a.most + b.most, a.edge + b.edge}
}

// uncertainty is that of the volume. A voxel at the edge is calcium in part.
func (a amount) uncertainty() Uncertainty {
	return uncertain(1, Term{Source: SourceThreshold, PlusMinus: max(a.most-a.volume, a.volume-a.least)}, Term{Source: SourceVoxel, PlusMinus: a.edge / 2})
}

// scoreOf gives the Agatston-style score, or the reason why there is none.
func (t *tube) scoreOf(s Series, contrast bool) (*float64, string) {
	switch {
	case contrast:
		return nil, "The scan holds contrast agent, and the score is defined for scans without it."
	case math.Abs(s.SliceDirection[2]) < axialLean:
		return nil, "The slices do not lie across the patient."
	case s.SliceThicknessMm == 0:
		return nil, "The slice thickness is not known."
	case s.SliceThicknessMm > scoreSliceMm || s.Spacing.Slice > scoreSliceMm:
		return nil, fmt.Sprintf("The slices are thicker or farther apart than %.0f mm.", scoreSliceMm)
	case t.noise > scoreNoise:
		return nil, fmt.Sprintf("The noise is above %d HU, so single voxels of blood would count.", scoreNoise)
	}
	return pointer(t.score*s.Spacing.Slice/scoreSliceMm, 0), ""
}

package appendix

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/closeup"
)

const (
	// fatFromMm and fatToMm enclose the fat around the tube.
	fatFromMm, fatToMm = 2.5, 10
	// clearLow and clearHigh are the values of fat with some fluid in it.
	clearLow, clearHigh = -160, -20
	// leastFatCells make a median.
	leastFatCells = 200
)

const (
	reasonFewFat = "there is too little fat around the structure"
	reasonNoRef  = "there is too little fat elsewhere in the scan to compare with"
)

// clearOf keeps the cells whose neighbours at all six sides, up to some cells away,
// are in the set as well.
func (s *scene) clearOf(set []bool, cells int) []bool {
	for range cells {
		next := slices.Clone(set)
		for i, in := range set {
			if in {
				s.Grid.Neighbours(i, func(j int) { next[i] = next[i] && set[j] })
			}
		}
		set = next
	}
	return set
}

// fatAround compares the fat close around the tube with that of the scan far from
// bowel.
func (s *scene) fatAround(away []float32, reference *Value) Fat {
	set := make([]bool, len(away))
	for i, hu := range s.Hu {
		set[i] = hu >= clearLow && hu <= clearHigh
	}
	collect := func(clear []bool) []float64 {
		var out []float64
		for i, d := range away {
			if clear[i] && d >= fatFromMm*fatFromMm && d <= fatToMm*fatToMm && s.off[i] > 4*wallMm*wallMm {
				out = append(out, float64(s.Hu[i]))
			}
		}
		return out
	}
	near := s.clearOf(set, 1)
	all := collect(near)
	if len(all) < leastFatCells {
		return Fat{Reason: reasonFewFat, ReferenceHu: reference}
	}
	usual := median(all)
	// Farther from vessels and walls less of them is in the cells.
	partial := 0.0
	if purer := collect(s.clearOf(near, 1)); len(purer) >= leastFatCells {
		partial = usual - median(purer)
	}
	off := make([]float64, len(all))
	for i, v := range all {
		off[i] = math.Abs(v - usual)
	}
	const toSigma, voxels = 1.4826, 8 // neighbouring cells share their noise
	noise := 2 * 1.25 * toSigma * median(off) / math.Sqrt(float64(len(all))/voxels)
	out := Fat{ReferenceHu: reference}
	out.AroundHu = new(measured.New(usual, 0, measured.Even(basisNoise, max(0.5, noise)), measured.Source{Basis: basisPartial, Minus: max(0, partial), Plus: max(0, -partial)}))
	if reference == nil {
		out.Reason = reasonNoRef
		return out
	}
	back := measured.Source{Basis: "the fat elsewhere", Minus: reference.Uncertainty.High - reference.Value, Plus: reference.Value - reference.Uncertainty.Low}
	out.DifferenceHu = new(measured.New(usual-reference.Value, 0, append(out.AroundHu.Uncertainty.Sources, back, measured.Even(basisAccuracy, closeup.AccuracyHu))...))
	out.Raised = new(out.DifferenceHu.Uncertainty.Low > 0)
	return out
}

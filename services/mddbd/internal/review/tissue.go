package review

import (
	"context"
	"fmt"
	"math"
	"mddb/internal/segment"
	"mddb/internal/stats"
	"slices"
)

const (
	// tissueRimMm is how far from the surface the tissue of an organ is
	// measured: farther than a candidate is looked for, since here nothing is
	// lost by leaving more out.
	tissueRimMm = 5
	// tissueTrimSDs is how many robust standard deviations from the median an
	// averaged value may lie. Vessels, cysts, calcifications and other foci lie
	// further off.
	tissueTrimSDs = 2.5
	// leastTissueMl is the least volume that is measured.
	leastTissueMl = 5
)

// Tissue describes the values of an organ away from its surface, without
// vessels and foci.
type Tissue struct {
	VolumeMl float64 `json:"volumeMl"`
	MeanHU   float64 `json:"meanHu"`
	MedianHU float64 `json:"medianHu"`
	// Error is that of the mean; nil for nothing measured.
	Error *stats.Uncertainty `json:"uncertainty,omitempty"`
}

// TissuePart is one of the four parts an organ is divided into at its middle.
type TissuePart struct {
	Name string `json:"name"`
	Tissue
}

// The names of the parts, by the sides of the patient.
var tissueParts = [4]string{"upperRight", "upperLeft", "lowerRight", "lowerLeft"}

// Tissue measures the whole and its parts; a part that is too small is left
// out, and there are none when all of them are.
func (s *Structure) Tissue(ctx context.Context) (Tissue, []TissuePart, error) {
	means, err := s.cellMeans(ctx)
	if err != nil {
		return Tissue{}, nil, err
	}
	var deep []int
	for i, d := range s.grid.Distances(s.solid, true) {
		if s.inside[i] && float64(d) > tissueRimMm*tissueRimMm {
			deep = append(deep, i)
		}
	}
	var all []float64
	var kept []int
	var parts []TissuePart
	for at, cells := range s.quarters(deep) {
		values := make([]float64, len(cells))
		for i, cell := range cells {
			values[i] = s.around(means, s.inside, cell)
		}
		low, high := usualRange(values)
		off := func(v float64) bool { return v < low || v > high }
		cells = slices.DeleteFunc(slices.Clone(cells), func(cell int) bool { return off(s.around(means, s.inside, cell)) })
		values = slices.DeleteFunc(values, off)
		if tissue := s.tissueOf(values, s.cellBlocks(cells, means)); tissue.VolumeMl >= leastTissueMl {
			parts, all = append(parts, TissuePart{tissueParts[at], tissue}), append(all, values...)
			kept = append(kept, cells...)
		}
	}
	return s.tissueOf(all, s.cellBlocks(kept, means)), parts, ctx.Err()
}

// quarters divides cells at the middle one along the axis of the body and from
// side to side.
func (s *Structure) quarters(list []int) (out [4][]int) {
	x, z := make([]float64, len(list)), make([]float64, len(list))
	for i, cell := range list {
		cx, cy, cz := s.grid.Place(cell)
		place := s.frame.Place(float64(s.part.Box.Slices.Start+cz*s.factor[2]), float64(s.part.Box.Rows.Start+cy*s.factor[1]),
			float64(s.part.Box.Columns.Start+cx*s.factor[0]))
		x[i], z[i] = place[0], place[2]
	}
	middleX, middleZ := middle(x), middle(z)
	for i, cell := range list {
		at := 0
		if z[i] < middleZ {
			at = 2
		}
		if x[i] >= middleX { // x rises to the left of the patient
			at++
		}
		out[at] = append(out[at], cell)
	}
	return out
}

// cellBlocks averages the cells of blocks at least half of which they fill.
func (s *Structure) cellBlocks(list []int, means []float64) []float64 {
	type sum struct{ n, hu float64 }
	var side [3]int
	for a := range side {
		side[a] = max(1, int(math.Round(segment.BlockMm/s.grid.Size[a])))
	}
	blocks := map[[3]int]sum{}
	for _, cell := range list {
		x, y, z := s.grid.Place(cell)
		at := [3]int{x / side[0], y / side[1], z / side[2]}
		blocks[at] = sum{blocks[at].n + 1, blocks[at].hu + means[cell]}
	}
	var out []float64
	for _, b := range blocks {
		if 2*b.n >= float64(side[0]*side[1]*side[2]) {
			out = append(out, b.hu/b.n)
		}
	}
	slices.Sort(out) // a map has no order, and sums depend on it
	return out
}

func (s *Structure) tissueOf(values, blocks []float64) Tissue {
	t := Tissue{VolumeMl: stats.Rounded(float64(len(values))*s.grid.CellVolume()/1000, 1), MedianHU: stats.Rounded(middle(values), 1)}
	for _, v := range values {
		t.MeanHU += v / float64(len(values))
	}
	t.MeanHU = stats.Rounded(t.MeanHU, 1)
	if half, ok := stats.MeanError(blocks); ok {
		t.Error = stats.Combine(1, stats.Term{Source: stats.SourceNoise, PlusMinus: half})
	}
	return t
}

// usualRange is what is left of values when those far from the median are left
// out, until nothing more is.
func usualRange(values []float64) (low, high float64) {
	low, high = math.Inf(-1), math.Inf(1)
	for {
		median := middle(values)
		off := make([]float64, len(values))
		for i, v := range values {
			off[i] = math.Abs(v - median)
		}
		far := tissueTrimSDs * max(leastSD, stats.MADToSD*middle(off))
		low, high = max(low, median-far), min(high, median+far)
		kept := slices.DeleteFunc(slices.Clone(values), func(v float64) bool { return v < low || v > high })
		if len(kept) == len(values) {
			return low, high
		}
		values = kept
	}
}

// middle is the median of values, 0 for none.
func middle(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	return sorted[len(sorted)/2]
}

// SuggestLowLiver is the suggestion for a liver, or a part of one, that is less
// dense than usual without contrast agent.
const SuggestLowLiver = "lowLiverDensity"

// LiverRules say when the density of a liver is low.
type LiverRules struct {
	// MinMeanHU is the least usual mean, MaxBelowSpleenHU how far it may lie
	// below that of the spleen, MinPartDifferenceHU how far a part must lie
	// below the median of the others to be listed.
	MinMeanHU, MaxBelowSpleenHU, MinPartDifferenceHU float64
}

// LowLiver is a suggestion about the liver, or the part that is named.
type LowLiver struct {
	Suggestion string   `json:"suggestion"`
	Part       string   `json:"part,omitempty"`
	Reasons    []string `json:"reasons"`
	// Beyond is true when a reason holds by more than the errors of the means;
	// absent when they are not known.
	Beyond *bool `json:"beyondMeasurementError,omitempty"`
}

// Judge applies the rules to a liver without contrast agent. spleen is nil when
// it was not measured.
func (r LiverRules) Judge(liver Tissue, parts []TissuePart, spleen *Tissue) []LowLiver {
	out := []LowLiver{}
	var reasons []string
	var beyond *bool
	margin := func(by float64, u *stats.Uncertainty) {
		if b := stats.Beyond(by, u); b != nil && (beyond == nil || *b) {
			beyond = b
		}
	}
	if liver.MeanHU < r.MinMeanHU {
		reasons = append(reasons, fmt.Sprintf("the mean of the liver is %g HU, below %g HU", liver.MeanHU, r.MinMeanHU))
		margin(r.MinMeanHU-liver.MeanHU, liver.Error)
	}
	if spleen != nil && spleen.MeanHU-liver.MeanHU > r.MaxBelowSpleenHU {
		reasons = append(reasons, fmt.Sprintf("the liver is %g HU less dense than the spleen, more than %g HU", stats.Rounded(spleen.MeanHU-liver.MeanHU, 1), r.MaxBelowSpleenHU))
		margin(spleen.MeanHU-liver.MeanHU-r.MaxBelowSpleenHU, stats.Difference(1, liver.Error, spleen.Error))
	}
	if len(reasons) > 0 {
		out = append(out, LowLiver{Suggestion: SuggestLowLiver, Reasons: reasons, Beyond: beyond})
	}
	return append(out, r.judgeParts(parts)...)
}

// judgeParts lists the parts that are less dense than the others.
func (r LiverRules) judgeParts(parts []TissuePart) []LowLiver {
	var out []LowLiver
	for i, part := range parts {
		var others []float64
		for j := range parts {
			if j != i {
				others = append(others, parts[j].MedianHU)
			}
		}
		if below := middle(others) - part.MedianHU; len(others) > 0 && below >= r.MinPartDifferenceHU {
			out = append(out, LowLiver{Suggestion: SuggestLowLiver, Part: part.Name,
				Reasons: []string{fmt.Sprintf("this part is %g HU less dense than the rest of the liver", stats.Rounded(below, 1))}})
		}
	}
	return out
}

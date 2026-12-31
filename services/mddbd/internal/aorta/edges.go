package aorta

const (
	// edgeSamples is over how many samples (2 mm) an edge is looked at on either side.
	edgeSamples = 4
	// densest is where values are cut that tell bone from soft tissue.
	densest = 3000
)

// tissue are the values an outline is looked for with.
type tissue struct {
	soft float64
	// lumen is the value of the blood, and contrast tells that it holds contrast
	// agent.
	lumen    float64
	contrast bool
	// prior is the radius in mm the neighbourhood suggests, and priorCost how
	// much half of it beside costs.
	prior, priorCost float64
	// level moves the value at which an edge is seen from halfway between the two
	// sides towards the inner one (1) or the outer one (-1).
	level int
}

// span is the part of the values from low to high in which an edge is seen.
func (t *tissue) span(low, high float64) (float64, float64) {
	switch t.level {
	case 1:
		return (low + high) / 2, high
	case -1:
		return low, (low + high) / 2
	}
	return low, high
}

// sums are the running sums of the samples of a ray, cut to low and high, so that
// the mean of any part of it is one difference.
type sums struct {
	low  float64
	upTo []float64
}

func sumsOf(line []float64, low, high float64) sums {
	s := sums{low, make([]float64, len(line)+1)}
	for k, v := range line {
		s.upTo[k+1] = s.upTo[k] + max(low, min(high, v))
	}
	return s
}

// mean is that of the samples from ≤ k < to, low where there are none.
func (s sums) mean(from, to int) float64 {
	from = min(max(0, from), len(s.upTo)-1)
	n := max(0, min(len(s.upTo)-1, to)-from)
	return (s.upTo[from+n] - s.upTo[from] + s.low*float64(max(0, 1-n))) / float64(max(1, n))
}

// edges says for every sample of a ray how much it looks like the outer wall.
func (t *tissue) edges(line []float64, withWall bool) []float64 {
	out := make([]float64, len(line))
	high := min(t.soft, t.lumen)
	middling := (high + fatValue) / 2
	low, top := t.span(fatValue, high)
	depth := top - low
	cut, all := sumsOf(line, low, top), sumsOf(line, fatValue, densest)
	var blood []float64
	if t.contrast {
		blood = t.lumenEdges(line)
	}
	inFat, past := 0, 0.0
	for k := int(leastRadius / radiusStep); k < len(line); k++ {
		if inFat++; line[k] >= middling {
			inFat = 0
		}
		if inFat > edgeSamples {
			past = crossed
		}
		middle, far := cut.mean(k, k+2), cut.mean(k+3, k+3+edgeSamples)
		best := max(0, valleyWeight*(min(cut.mean(k-edgeSamples-1, k-1), far)-middle)/depth)
		if withWall {
			best = max(best, (cut.mean(k-edgeSamples, k)-cut.mean(k+1, k+1+edgeSamples))/depth)
		}
		if t.contrast {
			best = max(best, lumenWeight*blood[k-int(wallMm/radiusStep)])
		} else if all.mean(k-edgeSamples, k) < high+60 && all.mean(k+2, k+2+edgeSamples) > high+boneAboveSoft && all.mean(k+2+2*edgeSamples, k+2+3*edgeSamples) > high+boneAboveSoft {
			best = max(best, boneWeight)
		}
		out[k] = clamped(best-past, -1, 1)
	}
	return out
}

// lumenEdges is for every sample how much the blood with contrast agent ends
// there.
func (t *tissue) lumenEdges(line []float64) []float64 {
	const near = 3
	low, top := t.span(t.soft, t.lumen)
	cut, all := sumsOf(line, low, top), sumsOf(line, low, densest)
	out := make([]float64, len(line))
	for k := range out {
		outer := cut.mean(k+1, k+1+near)
		if all.mean(k+1, k+1+near) > t.lumen+150 {
			outer = low // calcium or bone
		}
		out[k] = (cut.mean(k-near, k) - outer) / (top - low)
	}
	return out
}

package stats

import "math"

// Density describes the values of a set of voxels in HU.
type Density struct {
	Voxels int64   `json:"voxels"`
	Mean   float64 `json:"mean"`
	SD     float64 `json:"sd"`
	Median float64 `json:"median"`
	// RobustSD is the median distance from the median, scaled to the standard
	// deviation of a normal distribution. A few unusual voxels do not change it.
	RobustSD    float64     `json:"robustSd"`
	Percentiles Percentiles `json:"percentiles"`
	Min         float64     `json:"min"`
	Max         float64     `json:"max"`
	// IQR is P75 less P25.
	IQR float64 `json:"iqr"`
	// CV is SD over Mean; absent for a mean near 0 or below, where the zero of
	// the HU scale makes it meaningless.
	CV *float64 `json:"cv,omitempty"`
	// Skewness is above 0 when the tail is on the dense side.
	Skewness float64 `json:"skewness"`
	// MeanCI95 is where the mean of the tissue is expected with 95 % confidence.
	// Neighbouring voxels are not independent, so it comes from the averages of
	// Blocks blocks (MeanError); in a set too small for them, from its noise.
	MeanCI95 *Interval `json:"meanCi95,omitempty"`
	Blocks   int       `json:"blocks,omitempty"`
}

// Percentiles are values that a part of the voxels does not exceed.
type Percentiles struct {
	P1  float64 `json:"p1"`
	P5  float64 `json:"p5"`
	P25 float64 `json:"p25"`
	P50 float64 `json:"p50"`
	P75 float64 `json:"p75"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
}

// leastMeanForCV is the least mean in HU a coefficient of variation is given
// for.
const leastMeanForCV = 10

// Histogram counts values.
type Histogram struct {
	counts [math.MaxUint16 + 1]int32
	n      int64
}

// Add counts a value.
func (h *Histogram) Add(v int16) {
	h.counts[int(v)-math.MinInt16]++
	h.n++
}

// Count is how many values there are.
func (h *Histogram) Count() int64 { return h.n }

// Quantile is the least value that the given part of the voxels does not
// exceed.
func (h *Histogram) Quantile(part float64) float64 {
	need, seen := int64(math.Ceil(part*float64(h.n))), int64(0)
	for i, count := range h.counts {
		if seen += int64(count); seen >= max(1, need) {
			return float64(i + math.MinInt16)
		}
	}
	return 0
}

// MADToSD turns the median distance from the median into a standard deviation.
const MADToSD = 1.4826

// Density describes the counted values; all of it is 0 for none.
func (h *Histogram) Density() Density {
	d := Density{Voxels: h.n, Median: h.Quantile(0.5)}
	var off Histogram
	var sum float64
	h.each(func(v, n float64) {
		sum += n * v
		off.counts[int(min(math.MaxInt16, math.Abs(v-d.Median)))-math.MinInt16] += int32(n)
	})
	off.n = h.n
	n := float64(max(1, h.n))
	mean := sum / n
	var squares, cubes float64
	h.each(func(v, n float64) {
		squares, cubes = squares+n*(v-mean)*(v-mean), cubes+n*(v-mean)*(v-mean)*(v-mean)
	})
	sd := math.Sqrt(squares / n)
	if sd > 0 {
		d.Skewness = Rounded(cubes/n/(sd*sd*sd), 2)
	}
	if mean >= leastMeanForCV {
		d.CV = new(Rounded(sd/mean, 3))
	}
	d.Mean, d.SD, d.RobustSD = Rounded(mean, 1), Rounded(sd, 1), Rounded(MADToSD*off.Quantile(0.5), 1)
	p := &d.Percentiles
	for part, to := range map[float64]*float64{
		0.01: &p.P1, 0.05: &p.P5, 0.25: &p.P25, 0.5: &p.P50, 0.75: &p.P75, 0.95: &p.P95, 0.99: &p.P99, 1: &d.Max, 0: &d.Min,
	} {
		*to = h.Quantile(part)
	}
	d.IQR = p.P75 - p.P25
	return d
}

func (h *Histogram) each(use func(value, count float64)) {
	for i, count := range h.counts {
		if count > 0 {
			use(float64(i+math.MinInt16), float64(count))
		}
	}
}

// SetMeanError fills in the interval of the mean: half is half of it, blocks how
// many averages it comes from, 0 for a set too small for blocks.
func (d *Density) SetMeanError(half float64, blocks int) {
	d.MeanCI95, d.Blocks = &Interval{Rounded(d.Mean-half, 1), Rounded(d.Mean+half, 1)}, blocks
}

// MeanUncertainty is half the interval of the mean as an uncertainty; nil
// without one.
func (d *Density) MeanUncertainty(more ...Term) *Uncertainty {
	if d.MeanCI95 == nil {
		return nil
	}
	return Combine(1, append([]Term{{SourceNoise, (d.MeanCI95.High - d.MeanCI95.Low) / 2}}, more...)...)
}

// MeanError is half the 95 % confidence interval of a mean, by the method of
// batch means: the averages of blocks large enough to be independent scatter
// about the mean by as much as it is uncertain. ok is false for fewer than two.
func MeanError(blocks []float64) (half float64, ok bool) {
	if len(blocks) < 2 {
		return 0, false
	}
	return t95(len(blocks)-1) * sampleSD(blocks) / math.Sqrt(float64(len(blocks))), true
}

// Mean is the average, 0 for none.
func Mean(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v / float64(len(values))
	}
	return sum
}

func sampleSD(values []float64) float64 {
	mean, squares := Mean(values), 0.0
	for _, v := range values {
		squares += (v - mean) * (v - mean)
	}
	return math.Sqrt(squares / float64(len(values)-1))
}

// t95 is the two-sided 95 % quantile of Student's t distribution.
func t95(freedom int) float64 {
	table := [...]float64{12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228}
	if freedom <= len(table) {
		return table[freedom-1]
	}
	// Two terms of the expansion about the normal distribution: within 0.01.
	const z = 1.959964
	n := float64(freedom)
	return z + (z*z*z+z)/(4*n) + (5*z*z*z*z*z+16*z*z*z+3*z)/(96*n*n)
}

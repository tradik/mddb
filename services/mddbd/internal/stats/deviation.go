package stats

import "math"

// Deviation says how far the density of a part lies from the rest.
type Deviation struct {
	// ZRobust is the difference from the median in robust standard deviations of
	// the voxels of the whole, ZClassic that from the mean in plain ones.
	ZRobust  *float64 `json:"zRobust,omitempty"`
	ZClassic *float64 `json:"zClassic,omitempty"`
	// SurroundMeanHu is the mean of the tissue next to the part, CNR the
	// difference from it over the noise of the scan.
	SurroundMeanHu *float64 `json:"surroundMeanHu,omitempty"`
	CNR            *float64 `json:"cnr,omitempty"`
}

// Deviate compares a mean with the density of the whole and of the
// surroundings; nil surroundings or noise leave out what needs them.
func Deviate(mean float64, whole *Density, surround, noise *float64) Deviation {
	d := Deviation{ZRobust: over(mean-whole.Median, whole.RobustSD), ZClassic: over(mean-whole.Mean, whole.SD)}
	if surround != nil {
		d.SurroundMeanHu = new(Rounded(*surround, 1))
		if noise != nil {
			d.CNR = over(math.Abs(mean-*surround), *noise)
		}
	}
	return d
}

func over(difference, spread float64) *float64 {
	if spread <= 0 {
		return nil
	}
	return new(Rounded(difference/spread, 1))
}

// Trend is a straight line through values over time.
type Trend struct {
	Points int `json:"points"`
	// SlopePerYear is that of the least-squares line, StandardError its error,
	// CI95 the interval by Student's t distribution. With three points it is
	// wide, whatever the values.
	SlopePerYear  float64  `json:"slopePerYear"`
	StandardError float64  `json:"standardError"`
	CI95          Interval `json:"ci95"`
}

// LeastTrend is the least number of dates for a trend.
const LeastTrend = 3

// TrendOf fits a line; nil for fewer than LeastTrend points or no distance
// between them.
func TrendOf(years, values []float64) *Trend {
	n := len(years)
	if n < LeastTrend {
		return nil
	}
	meanX, meanY := Mean(years), Mean(values)
	var xx, xy float64
	for i, x := range years {
		xx, xy = xx+(x-meanX)*(x-meanX), xy+(x-meanX)*(values[i]-meanY)
	}
	if xx == 0 {
		return nil
	}
	slope, rest := xy/xx, 0.0
	for i, x := range years {
		off := values[i] - meanY - slope*(x-meanX)
		rest += off * off
	}
	se := math.Sqrt(rest / float64(n-2) / xx)
	half := t95(n-2) * se
	return &Trend{n, Rounded(slope, 2), Rounded(se, 2), Interval{Rounded(slope-half, 2), Rounded(slope+half, 2)}}
}

// Frequency is the part of trials with an outcome.
type Frequency struct {
	Rate float64 `json:"rate"`
	// Upper95 is the largest true rate that fits what was counted, with 95 %
	// confidence (Wilson). It is above 0 also when nothing was counted.
	Upper95 float64 `json:"upper95"`
	Trials  int     `json:"trials"`
}

// RateOf is the rate of hits among trials, at least one.
func RateOf(hits, trials int) Frequency {
	const z = 1.644854 // one-sided
	n := float64(trials)
	p := float64(hits) / n
	upper := (p + z*z/(2*n) + z*math.Sqrt(p*(1-p)/n+z*z/(4*n*n))) / (1 + z*z/n)
	return Frequency{Rounded(p, 4), math.Ceil(min(1, upper)*1e4) / 1e4, trials}
}

// PercentileOf is the part of the values below v, in percent.
func PercentileOf(v float64, values []float64) float64 {
	below := 0
	for _, o := range values {
		if o < v {
			below++
		}
	}
	return Rounded(100*float64(below)/float64(max(1, len(values))), 1)
}

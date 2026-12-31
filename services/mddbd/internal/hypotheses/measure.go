package hypotheses

import "math"

// The measured factors.
const (
	// MeasurePosition is the probability that a focus that did not move is found
	// again within MatchMm, given the error of the distance.
	MeasurePosition = "positionReproduced"
	// MeasureBetweenPresent is the probability of what the scans between the
	// treatment and the last date show, when the focus was there all the time.
	MeasureBetweenPresent = "scansBetweenPresent"
	// MeasureBetweenNew is the same for a focus that formed after the treatment, at
	// a time spread like the cumulative rate of the factor it uses.
	MeasureBetweenNew = "scansBetweenNew"
)

// measures lists the measured factors with the classes of the factors they use:
// how often a focus that is there is marked, and the rate over the years.
func measures() map[string][]string {
	return map[string][]string{
		MeasurePosition:       nil,
		MeasureBetweenPresent: {ClassAssumed},
		MeasureBetweenNew:     {ClassAssumed, ClassPublished},
	}
}

// falseMarkLimit is the largest part of other places as dense as this one with
// which package review still calls a place raised.
const falseMarkLimit = 0.05

// position reads the bound of the error as that of an even distribution along
// each axis, whose standard deviation is the bound by √3 (JCGM 100:2008, 4.3.7).
// The range reads it as one and as three standard deviations.
func (c *course) position() span {
	v := c.displacement
	bound := max(v.Uncertainty.High-v.Value, v.Value-v.Uncertainty.Low, 0)
	if len(v.Uncertainty.Sources) > 0 {
		// The interval is cut off at 0, its sources are not.
		bound = 0
		for _, s := range v.Uncertainty.Sources {
			bound = math.Hypot(bound, max(s.Minus, s.Plus))
		}
	}
	return span{reached(c.match, bound), reached(c.match, bound/math.Sqrt(3)), reached(c.match, bound/3)}
}

// reached is the probability that an error with a standard deviation along each
// of three axes is not longer than mm.
func reached(mm, deviation float64) float64 {
	if deviation == 0 {
		return 1
	}
	x := mm / deviation
	return math.Erf(x/math.Sqrt2) - math.Sqrt(2/math.Pi)*x*math.Exp(-x*x/2)
}

func (d *dated) marked() bool { return d.State != StateNotRaised }

// ifPresent and ifAbsent are the probabilities of what a scan shows.
func (d *dated) ifPresent(seen float64) float64 {
	if d.marked() {
		return seen
	}
	return 1 - seen
}

func (d *dated) ifAbsent() span {
	mark := span{0, falseMarkLimit, falseMarkLimit}
	if f := d.FalseMarks; f != nil && d.marked() {
		low, high := wilson(f.Rate, f.Trials)
		mark = span{low, f.Rate, max(high, f.Upper95)}
	}
	if d.marked() {
		return mark
	}
	return span{1 - mark.high, 1 - mark.value, 1 - mark.low}
}

func (c *course) betweenPresent(seen float64) float64 {
	p := 1.0
	for i := range c.between {
		p *= c.between[i].ifPresent(seen)
	}
	return p
}

// betweenNew adds up the intervals between scans in which the focus can have
// formed. The scans count as independent.
func (c *course) betweenNew(seen float64, rate *Factor) span {
	formed := func(i int) float64 {
		if i == len(c.between) {
			return 1
		}
		now, ok := rate.published(c.years)
		if !ok || now.value == 0 {
			return c.yearsBefore[i] / c.years // even over time
		}
		then, _ := rate.published(c.yearsBefore[i])
		return then.value / now.value
	}
	var out span
	absent, before := span{1, 1, 1}, 0.0
	for i := range len(c.between) + 1 {
		p := formed(i)
		weight := p - before
		for j := i; j < len(c.between); j++ {
			weight *= c.between[j].ifPresent(seen)
		}
		out.low += weight * absent.low
		out.value += weight * absent.value
		out.high += weight * absent.high
		before = p
		if i < len(c.between) {
			a := c.between[i].ifAbsent()
			absent.low, absent.value, absent.high = absent.low*a.low, absent.value*a.value, absent.high*a.high
		}
	}
	return out
}

package imgcompare

// Values selects what is compared for each interval.
type Values string

// The interval values. Any other value counts as ValuesFraction.
const (
	// ValuesFraction compares voxels / reference voxels, which depends less on
	// the scanned length than a volume does.
	ValuesFraction Values = "fraction"
	// ValuesVolume compares mm³.
	ValuesVolume Values = "volume"
	// ValuesBoth compares both.
	ValuesBoth Values = "both"
)

// The defaults and fixed numbers of the two rules.
const (
	DefaultMinChangePercent = 20
	DefaultMaxZ             = 3.5
	// MinHistory is how many other comparable points a band needs.
	MinHistory = 4
	// MADFloorPercent is the smallest spread assumed, in percent of |median|:
	// identical past values must not turn rounding into a flag.
	MADFloorPercent = 1
)

// Floors are the smallest spreads assumed when the median is 0, where a floor
// in percent of the median would be 0 too. With the default MaxZ a value is
// flagged beyond about 5.2 floors.
type Floors struct {
	Fraction  float64 // default 0.001
	VolumeMm3 float64 // default 100
	Scalar    float64 // default 1
}

// Options tune a comparison. The zero value uses every default; a number that
// is not positive and finite is replaced by its default.
type Options struct {
	// Baseline is a series key, or a study date for the first series of that
	// day. Empty means the first point that has calibrated values and no
	// missing slices, or the first point when there is none.
	Baseline string
	// MinChangePercent is the threshold of the short-history rule.
	MinChangePercent float64
	// MaxZ is the modified z-score a value may reach before it is flagged.
	MaxZ float64
	// Intervals to compare; nil means DefaultIntervals.
	Intervals []Interval
	// Scalars to compare; nil means all that any series has, sorted by name.
	// An empty, non-nil slice means none.
	Scalars []string
	Values  Values
	Floors  Floors
}

func (o Options) withDefaults() Options {
	o.MinChangePercent = positiveOr(o.MinChangePercent, DefaultMinChangePercent)
	o.MaxZ = positiveOr(o.MaxZ, DefaultMaxZ)
	o.Floors.Fraction = positiveOr(o.Floors.Fraction, 0.001)
	o.Floors.VolumeMm3 = positiveOr(o.Floors.VolumeMm3, 100)
	o.Floors.Scalar = positiveOr(o.Floors.Scalar, 1)
	if o.Intervals == nil {
		o.Intervals = DefaultIntervals()
	}
	if o.Values != ValuesVolume && o.Values != ValuesBoth {
		o.Values = ValuesFraction
	}
	return o
}

func positiveOr(v, fallback float64) float64 {
	if clean, ok := usable(v); ok && clean > 0 {
		return clean
	}
	return fallback
}

package imgcompare

import (
	"slices"
	"strconv"
	"strings"

	"mddb/internal/stats"
)

// Contrast says whether a contrast agent was recorded for a series.
type Contrast string

// The contrast states. Any other value, the empty one included, counts as
// unknown.
const (
	ContrastYes     Contrast = "yes"
	ContrastNo      Contrast = "no"
	ContrastUnknown Contrast = "unknown"
)

// IssueGap is the geometry issue code for missing slices. Any code that
// contains "gap", in either case, is read the same way.
const IssueGap = "gap"

// projectionModalities are the X-ray modalities whose stored values depend on
// exposure and processing and so cannot be compared as numbers.
var projectionModalities = []string{"CR", "DX", "RG", "MG", "IO", "PX", "XA", "RF"}

// Interval is a range of HU values. A voxel belongs to it when
// Min <= value < Max; the caller that counts voxels applies the rule.
type Interval struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Name returns the interval as its two numbers, for example "-20..100".
func (i Interval) Name() string {
	return strconv.FormatFloat(i.Min, 'f', -1, 64) + ".." + strconv.FormatFloat(i.Max, 'f', -1, 64)
}

// valid reports whether the bounds are finite and in order, which JSON output
// and matching both need.
func (i Interval) valid() bool {
	_, minOK := usable(i.Min)
	_, maxOK := usable(i.Max)
	return minOK && maxOK && i.Min < i.Max
}

// DefaultReferenceMin is the HU value above which voxels count towards
// Measurements.ReferenceVoxels when the default intervals are used.
const DefaultReferenceMin = -500

// DefaultIntervals returns the seven HU intervals compared by default.
func DefaultIntervals() []Interval {
	return []Interval{
		{-1024, -900}, {-900, -500}, {-500, -150}, {-150, -20},
		{-20, 100}, {100, 300}, {300, 3071},
	}
}

// IntervalMeasurement is what was counted in one interval of one series.
type IntervalMeasurement struct {
	Interval

	Voxels    int64   `json:"voxels"`
	VolumeMm3 float64 `json:"volumeMm3"`
}

// Measurements are the stored numbers of one series.
type Measurements struct {
	Intervals []IntervalMeasurement `json:"intervals,omitempty"`
	// ReferenceVoxels is the count that fractions are taken against.
	ReferenceVoxels int64 `json:"referenceVoxels"`
	// VolumeMm3 is the volume of the measured part itself, for values that were
	// measured inside a mask; nil when there is none.
	VolumeMm3 *float64 `json:"volumeMm3,omitempty"`
	// Scalars are optional named values such as "mean", "sd" or "p95".
	Scalars map[string]float64 `json:"scalars,omitempty"`
	// Errors are the uncertainties of values, by the ID of the measure. A value
	// without one is compared as if it were exact.
	Errors map[string]*stats.Uncertainty `json:"errors,omitempty"`
}

// Series describes one time point. A zero or non-finite number and an empty
// string mean "not recorded".
type Series struct {
	// StudyDate is YYYY-MM-DD.
	StudyDate string `json:"studyDate"`
	// Key identifies the series; it must be unique within one comparison.
	Key      string `json:"seriesKey"`
	Modality string `json:"modality"`
	BodyPart string `json:"bodyPart"`
	// Calibrated is true when the values are HU.
	Calibrated     bool     `json:"calibrated"`
	Kernel         string   `json:"kernel"`
	Contrast       Contrast `json:"contrast"`
	SliceThickness float64  `json:"sliceThickness"`
	// PixelSpacing is the distance between rows and between columns in mm.
	PixelSpacing [2]float64 `json:"pixelSpacing"`
	// CoverageMm is the scanned length perpendicular to the slices.
	CoverageMm float64 `json:"coverageMm"`
	// Orientation holds the direction cosines of the row and of the column.
	Orientation         [6]float64 `json:"orientation"`
	GeometryIssues      []string   `json:"geometryIssues,omitempty"`
	FrameOfReferenceUID string     `json:"frameOfReferenceUid"`
	// MaskMethod says how the mask was made that the values were measured
	// inside, with its parameters. Empty means whole-series values, or a series
	// without a mask.
	MaskMethod   string       `json:"maskMethod,omitempty"`
	Measurements Measurements `json:"measurements"`
}

// isProjection reports whether the series is a projection X-ray.
func (s *Series) isProjection() bool {
	return slices.Contains(projectionModalities, fold(s.Modality))
}

// hasValues reports whether the numbers of the series are on the HU scale. The
// modality wins over the flag: a projection never carries calibrated values.
func (s *Series) hasValues() bool {
	return s.Calibrated && !s.isProjection()
}

// hasGap reports whether slices are missing.
func (s *Series) hasGap() bool {
	return slices.ContainsFunc(s.GeometryIssues, isGapCode)
}

func isGapCode(code string) bool {
	return strings.Contains(strings.ToLower(code), IssueGap)
}

// fold makes recorded text comparable: sites differ in case and padding.
func fold(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

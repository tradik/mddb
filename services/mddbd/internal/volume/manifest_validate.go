package volume

import (
	"errors"
	"fmt"
	"math"
)

// ErrInvalidManifest reports a manifest whose content is inconsistent or out
// of bounds.
var ErrInvalidManifest = errors.New("volume: invalid manifest")

const (
	maxTextLength     = 64 // the longest identifier the source format allows
	maxIssues         = 32
	maxHistogramBins  = 4096
	directionAccuracy = 1e-2
	// Sums of rounded numbers are compared with this relative allowance.
	sumAccuracy = 1e-6
)

// Validate reports the first inconsistency. Messages name fields and slice
// numbers, never identifiers or values from the source.
func (m Manifest) Validate() error {
	if m.FormatVersion != ManifestVersion {
		return fmt.Errorf("%w: manifest version %d", ErrUnsupportedVersion, m.FormatVersion)
	}
	for _, check := range []func() error{
		m.checkFormat, m.checkGeometry, m.checkSlices, m.checkStatistics,
	} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidManifest, fmt.Sprintf(format, args...))
}

func (m Manifest) checkFormat() error {
	if err := checkDimensions(m.Rows, m.Cols); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	if m.BandRows < 1 || m.BandRows > m.Rows {
		return invalid("bandRows is not between 1 and rows")
	}
	if _, err := bandBytes(m.Cols, m.BandRows); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	if m.BitsStored < 1 || m.BitsStored > 8*bytesPerValue {
		return invalid("bitsStored is not between 1 and 16")
	}
	if !isText(m.Modality) || !isText(m.PhotometricInterpretation) {
		return invalid("modality and photometricInterpretation must have 1 to %d characters", maxTextLength)
	}
	if m.SeriesDocId == "" {
		return invalid("seriesDocId is missing")
	}
	if m.SubjectId == "" {
		return invalid("subjectId is missing")
	}
	if !isStatement(m.Recognizable) {
		return invalid("recognizable is neither yes nor no")
	}
	return nil
}

func isText(text string) bool {
	return text != "" && len(text) <= maxTextLength
}

func (m Manifest) checkGeometry() error {
	if s := m.PixelSpacing; s != nil && (!isPositive(s.Row) || !isPositive(s.Col)) {
		return invalid("pixelSpacing is not positive")
	}
	if !isFinite(m.SliceSpacing) || m.SliceSpacing < 0 {
		return invalid("sliceSpacing is negative or not finite")
	}
	if len(m.FrameOfReferenceUid) > maxTextLength {
		return invalid("frameOfReferenceUid is too long")
	}
	if len(m.GeometryIssues) > maxIssues {
		return invalid("more than %d geometryIssues", maxIssues)
	}
	for _, code := range m.GeometryIssues {
		if !isText(code) {
			return invalid("a code in geometryIssues must have 1 to %d characters", maxTextLength)
		}
	}
	if m.Geometry == nil {
		return nil
	}
	return m.Geometry.check()
}

func (g Geometry) check() error {
	if !isFinite(g.Origin[:]...) {
		return invalid("origin is not finite")
	}
	for _, direction := range []Vector{g.RowDirection, g.ColDirection} {
		if !isNear(dot(direction, direction), 1, directionAccuracy) {
			return invalid("a direction does not have length 1")
		}
	}
	if math.Abs(dot(g.RowDirection, g.ColDirection)) > directionAccuracy {
		return invalid("rowDirection and colDirection are not perpendicular")
	}
	if !near(cross(g.RowDirection, g.ColDirection), g.SliceNormal, directionAccuracy) {
		return invalid("sliceNormal is not the cross product of the directions")
	}
	return nil
}

func (m Manifest) checkSlices() error {
	if len(m.Slices) < 1 || len(m.Slices) > MaxSlices {
		return invalid("%d slices, must be 1 to %d", len(m.Slices), MaxSlices)
	}
	bands := countBands(m.Rows, m.BandRows)
	rawBytes := int64(m.Rows) * int64(m.Cols) * bytesPerValue
	seen := make(map[string]bool, len(m.Slices))
	totals := Totals{Slices: len(m.Slices)}
	for i, slice := range m.Slices {
		if err := slice.check(bands, rawBytes); err != nil {
			return fmt.Errorf("%w (slice %d)", err, i)
		}
		if seen[slice.SopHash] {
			return invalid("slice %d is listed twice", i)
		}
		seen[slice.SopHash] = true
		if i > 0 && compareSlices(m.Slices[i-1], slice) > 0 {
			return invalid("slice %d is out of order", i)
		}
		totals.RawBytes += slice.RawBytes
		totals.StoredBytes += slice.StoredBytes
	}
	if m.Totals != totals {
		return invalid("totals do not match the slices")
	}
	return nil
}

func (s Slice) check(bands int, rawBytes int64) error {
	if !isLowerHex(s.SopHash, sopHashLength) || !isLowerHex(s.Digest, digestLength) {
		return invalid("sopHash or digest has the wrong form")
	}
	if !isFinite(s.Position, s.RescaleSlope, s.RescaleIntercept) || !isFinite(s.ImagePosition[:]...) {
		return invalid("a number is not finite")
	}
	if s.RescaleSlope == 0 {
		return invalid("rescaleSlope is 0")
	}
	if !isStatement(s.BurnedIn) {
		return invalid("burnedIn is neither yes nor no")
	}
	if s.Bands != bands || s.RawBytes != rawBytes {
		return invalid("bands or rawBytes do not match the slice size")
	}
	// Compression adds a few bytes to data it cannot shrink, never a multiple;
	// the upper limit also keeps the totals from overflowing.
	if s.StoredBytes < int64(bands)*BandHeaderBytes || s.StoredBytes > 2*(rawBytes+int64(bands)*BandHeaderBytes) {
		return invalid("storedBytes is impossible for the slice size")
	}
	return nil
}

func (m Manifest) checkStatistics() error {
	if w := m.Window; w != nil && (!isFinite(w.Center) || !isPositive(w.Width)) {
		return invalid("window is not finite or has no width")
	}
	s := m.Statistics
	if s == nil {
		return nil
	}
	if !isFinite(s.Min, s.Max, s.Mean, s.StdDev) || s.Min > s.Max || s.StdDev < 0 {
		return invalid("statistics are not finite or contradict each other")
	}
	// A mean accumulated in floating point may miss the range by a rounding.
	allowance := sumAccuracy * (1 + math.Abs(s.Min) + math.Abs(s.Max))
	if s.Mean < s.Min-allowance || s.Mean > s.Max+allowance {
		return invalid("statistics.mean is outside min and max")
	}
	if s.Histogram == nil {
		return nil
	}
	return s.Histogram.check()
}

func (h Histogram) check() error {
	if len(h.Counts) < 1 || len(h.Counts) > maxHistogramBins {
		return invalid("histogram has %d bins, must be 1 to %d", len(h.Counts), maxHistogramBins)
	}
	if !isFinite(h.Low, h.High) || !isPositive(h.BinWidth) {
		return invalid("histogram range is not finite or binWidth is not positive")
	}
	high := h.Low + h.BinWidth*float64(len(h.Counts))
	if !isNear(high, h.High, sumAccuracy*(1+math.Abs(h.Low)+math.Abs(h.High))) {
		return invalid("histogram range does not match its bins")
	}
	for _, count := range h.Counts {
		if count < 0 {
			return invalid("histogram has a negative count")
		}
	}
	return nil
}

func isFinite(numbers ...float64) bool {
	for _, number := range numbers {
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return false
		}
	}
	return true
}

// isNear reports whether a number is at most tolerance from another. It is false for
// NaN.
func isNear(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

func isPositive(number float64) bool {
	return isFinite(number) && number > 0
}

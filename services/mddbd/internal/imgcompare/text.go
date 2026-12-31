package imgcompare

import (
	"math"
	"strconv"
	"strings"
)

// The statements that hold for every comparison or for one kind of it.
const (
	caveatNotAligned   = "The studies are not aligned to each other: whole-series values are compared, not positions."
	caveatWhatWasScan  = "A whole-series value depends on what was scanned, so a different scan range can change it."
	caveatMasks        = "The values are those of whole masks, which are made separately for each date: a difference can come from the masks alone."
	caveatCandidate    = "A candidate is a measured difference for a person to review."
	caveatShortHistory = "The history is too short for a statistical band where fewer than 4 other points are comparable; a percent threshold is used there."
	caveatScalar       = "The zero of the HU scale is a convention, so a small change of a value near 0 gives a large percent."
	caveatProjection   = "Projection X-ray values are not calibrated, so no numbers are compared; the timeline lists dates and technical differences."
	caveatBaseline     = "The requested baseline is not among the points; the default baseline was used."

	textShortHistory = " The history is too short for a statistical band."
	textWithinError  = " It is not flagged, because the difference lies within the measurement error."
	textForReview    = " It is a candidate for review."
)

// tidy rounds a computed number to 10 significant digits, which removes the
// digits that binary arithmetic adds (0.30000000000000004).
func tidy(v float64) float64 {
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 10, 64), 64)
	return rounded
}

// number writes v with 4 significant digits, without an exponent for ordinary
// sizes.
func number(v float64) string {
	short := strconv.FormatFloat(v, 'g', 4, 64)
	if size := math.Abs(v); size != 0 && (size < 1e-6 || size >= 1e15) {
		return short
	}
	rounded, _ := strconv.ParseFloat(short, 64)
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func withUnit(v float64, unit string) string {
	return strings.TrimSpace(number(v) + " " + unit)
}

func signed(v float64) string {
	if v > 0 {
		return "+" + number(v)
	}
	return number(v)
}

// count writes n with a noun in the right number.
func count(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(n) + " " + plural
}

func bandStatement(m *measure, value float64, b *Band, outside bool) string {
	position := "inside"
	if outside {
		position = "outside"
	}
	return m.label + " is " + withUnit(value, m.unit) + ", " + position + " the band " +
		number(b.Low) + " to " + withUnit(b.High, m.unit) + " from " + strconv.Itoa(b.Points) + " other points."
}

func thresholdStatement(m *measure, previousDate string, t *Threshold, outside bool) string {
	relation := "within"
	if outside {
		relation = "more than"
	}
	return m.label + " changed by " + signed(t.ChangePercent) + " % since " + previousDate + ", " +
		relation + " the limit of " + number(t.LimitPercent) + " %." + textShortHistory
}

func zeroStatement(m *measure, change *Change) string {
	return m.label + " was 0 on " + change.StudyDate + ", so there is no percent change and the threshold is not applied; the difference is " +
		strings.TrimSpace(signed(change.Difference)+" "+m.unit) + "." + textShortHistory
}

// checkNames are the words used for the checks that can withhold a flag.
var checkNames = map[string]string{
	CheckKernel:         "reconstruction kernel",
	CheckContrast:       "use of a contrast agent",
	CheckSliceThickness: "slice thickness",
	CheckPixelSpacing:   "in-plane spacing",
	CheckCoverage:       "scanned length",
	CheckOrientation:    "slice orientation",
	CheckMaskMethod:     "way the mask was made",
}

func suppressedStatement(codes []string) string {
	names := make([]string, len(codes))
	for i, code := range codes {
		names[i] = checkNames[code]
	}
	return " It is not flagged, because the series differ in: " + strings.Join(names, ", ") + "."
}

func summaryStatement(s *Summary) string {
	switch {
	case s.Points == 0:
		return "There are no points to compare."
	case !s.ValuesCompared:
		return count(s.Points, "point", "points") + " listed; no numbers are compared."
	}
	return count(len(s.Candidates), "candidate", "candidates") + " for review; " +
		strconv.Itoa(s.Comparable) + " of " + count(s.Points, "point", "points") + " comparable, " +
		strconv.Itoa(s.FlagSuppressed) + " shown without flags, " + strconv.Itoa(len(s.LeftOut)) + " left out."
}

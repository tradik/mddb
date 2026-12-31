package imgcompare

import (
	"math"
	"slices"
	"strings"
)

// Outcome is what a check means for the comparison.
type Outcome string

// The outcomes, from harmless to decisive.
const (
	// OutcomePass: the two series agree within the limit.
	OutcomePass Outcome = "pass"
	// OutcomeNote: worth knowing, without effect on the comparison.
	OutcomeNote Outcome = "note"
	// OutcomeSuppresses: values are shown, the review flag is withheld.
	OutcomeSuppresses Outcome = "suppresses"
	// OutcomeBlocks: the values are not compared.
	OutcomeBlocks Outcome = "blocks"
)

// The check codes, in the order Comparable returns them.
const (
	CheckModality         = "modality"
	CheckBodyPart         = "bodyPart"
	CheckCalibration      = "calibration"
	CheckSliceGaps        = "sliceGaps"
	CheckKernel           = "kernel"
	CheckContrast         = "contrast"
	CheckSliceThickness   = "sliceThickness"
	CheckPixelSpacing     = "pixelSpacing"
	CheckCoverage         = "coverage"
	CheckOrientation      = "orientation"
	CheckGeometry         = "geometry"
	CheckFrameOfReference = "frameOfReference"
	// CheckMaskMethod is only made between two series that both have a mask.
	CheckMaskMethod = "maskMethod"
)

// The limits a difference must exceed to withhold the review flag.
const (
	LimitThicknessPercent   = 25
	LimitSpacingPercent     = 25
	LimitCoveragePercent    = 10
	LimitOrientationDegrees = 5
	unitPercent             = "%"
	unitDegrees             = "degrees"
	valueNotRecorded        = "not recorded"
)

// Check is one comparability check of a series against a reference series.
type Check struct {
	Code    string  `json:"code"`
	Outcome Outcome `json:"outcome"`
	// Reference and Value are the two recorded values as text.
	Reference string `json:"reference"`
	Value     string `json:"value"`
	// Difference and Limit are given for checks with a numeric limit, in Unit.
	Difference *float64 `json:"difference,omitempty"`
	Limit      *float64 `json:"limit,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	Statement  string   `json:"statement"`
}

// Comparable runs every check of series b against reference a and returns them
// all, passed ones included, in a fixed order. Percent differences are relative
// to a. A property recorded for only one of the two series counts as different;
// one recorded for neither is a note.
func Comparable(a, b Series) []Check {
	checks := []Check{
		checkText(textCheck{CheckModality, "modality", "modalities", OutcomeBlocks}, a.Modality, b.Modality),
		checkText(textCheck{CheckBodyPart, "body part", "body parts", OutcomeBlocks}, a.BodyPart, b.BodyPart),
		checkCalibration(&a, &b),
		checkGaps(&a, &b),
		checkText(textCheck{CheckKernel, "reconstruction kernel", "reconstruction kernels", OutcomeSuppresses}, a.Kernel, b.Kernel),
		checkContrast(a.Contrast, b.Contrast),
		checkLengths(lengthCheck{CheckSliceThickness, "slice thickness", LimitThicknessPercent}, []float64{a.SliceThickness}, []float64{b.SliceThickness}),
		checkLengths(lengthCheck{CheckPixelSpacing, "in-plane spacing", LimitSpacingPercent}, a.PixelSpacing[:], b.PixelSpacing[:]),
		checkLengths(lengthCheck{CheckCoverage, "scanned length", LimitCoveragePercent}, []float64{a.CoverageMm}, []float64{b.CoverageMm}),
		checkOrientation(a.Orientation, b.Orientation),
		checkGeometry(&a, &b),
		checkFrame(a.FrameOfReferenceUID, b.FrameOfReferenceUID),
	}
	if a.MaskMethod != "" && b.MaskMethod != "" {
		checks = append(checks, checkText(textCheck{CheckMaskMethod, "way the mask was made", "ways the masks were made", OutcomeSuppresses},
			a.MaskMethod, b.MaskMethod))
	}
	return checks
}

// textCheck describes a check of two recorded texts.
type textCheck struct {
	code, name, plural string
	onDifference       Outcome
}

func checkText(c textCheck, a, b string) Check {
	check := Check{Code: c.code, Reference: orNotRecorded(a), Value: orNotRecorded(b)}
	check.Outcome, check.Statement = recordedOutcome(c.name, fold(a) != "", fold(b) != "", c.onDifference)
	if check.Statement != "" {
		return check
	}
	if fold(a) == fold(b) {
		check.Outcome, check.Statement = OutcomePass, "The "+c.name+" is the same."
		return check
	}
	check.Outcome, check.Statement = c.onDifference, "The "+c.plural+" differ."
	return check
}

// recordedOutcome handles a property missing on one side or both. The statement
// is empty when both sides have it and the values decide.
func recordedOutcome(name string, hasA, hasB bool, onDifference Outcome) (Outcome, string) {
	switch {
	case hasA && hasB:
		return OutcomePass, ""
	case hasA || hasB:
		return onDifference, "The " + name + " is recorded for only one of the two series."
	}
	return OutcomeNote, "The " + name + " is not recorded for either series."
}

func orNotRecorded(s string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return valueNotRecorded
}

func checkCalibration(a, b *Series) Check {
	check := Check{Code: CheckCalibration, Reference: scaleName(a), Value: scaleName(b)}
	if a.hasValues() && b.hasValues() {
		check.Outcome, check.Statement = OutcomePass, "Both series hold calibrated values (HU)."
		return check
	}
	check.Outcome, check.Statement = OutcomeBlocks, "The values are not calibrated in both series, so their numbers cannot be compared."
	return check
}

func scaleName(s *Series) string {
	if s.hasValues() {
		return "HU"
	}
	return "uncalibrated"
}

func checkGaps(a, b *Series) Check {
	check := Check{Code: CheckSliceGaps, Reference: gapName(a), Value: gapName(b)}
	if a.hasGap() || b.hasGap() {
		check.Outcome, check.Statement = OutcomeBlocks, "Slices are missing, so the volumes are incomplete."
		return check
	}
	check.Outcome, check.Statement = OutcomePass, "No slices are reported missing."
	return check
}

func gapName(s *Series) string {
	if s.hasGap() {
		return "slices missing"
	}
	return "complete"
}

func checkContrast(a, b Contrast) Check {
	a, b = knownContrast(a), knownContrast(b)
	check := Check{Code: CheckContrast, Reference: string(a), Value: string(b)}
	check.Outcome, check.Statement = recordedOutcome("use of a contrast agent", a != ContrastUnknown, b != ContrastUnknown, OutcomeSuppresses)
	switch {
	case check.Statement != "":
	case a == b:
		check.Statement = "The use of a contrast agent is the same."
	default:
		check.Outcome, check.Statement = OutcomeSuppresses, "A contrast agent was used in only one of the two series."
	}
	return check
}

func knownContrast(c Contrast) Contrast {
	switch folded := Contrast(strings.ToLower(strings.TrimSpace(string(c)))); folded {
	case ContrastYes, ContrastNo:
		return folded
	}
	return ContrastUnknown
}

// lengthCheck describes a check of lengths in mm with a limit in percent.
type lengthCheck struct {
	code, name string
	limit      float64
}

func checkLengths(c lengthCheck, a, b []float64) Check {
	check := Check{Code: c.code, Reference: lengthText(a), Value: lengthText(b), Limit: &c.limit, Unit: unitPercent}
	check.Outcome, check.Statement = recordedOutcome(c.name, recorded(a), recorded(b), OutcomeSuppresses)
	if check.Statement != "" {
		return check
	}
	var largest float64
	for i := range a {
		percent, _ := percentChange(a[i], b[i])
		largest = max(largest, math.Abs(percent))
	}
	return check.withDifference(c.name, largest)
}

// withDifference completes a check that has a numeric limit.
func (c Check) withDifference(name string, difference float64) Check {
	shown := tidy(difference)
	c.Difference = &shown
	amounts := withUnit(difference, c.Unit)
	limit := withUnit(*c.Limit, c.Unit)
	if exceeds(difference, *c.Limit) {
		c.Outcome = OutcomeSuppresses
		c.Statement = "The " + name + " differs by " + amounts + ", more than the limit of " + limit + "."
		return c
	}
	c.Outcome = OutcomePass
	c.Statement = "The " + name + " differs by " + amounts + ", within the limit of " + limit + "."
	return c
}

// recorded reports whether every length is a usable positive number.
func recorded(lengths []float64) bool {
	return !slices.ContainsFunc(lengths, func(v float64) bool {
		clean, ok := usable(v)
		return !ok || clean <= 0
	})
}

func lengthText(lengths []float64) string {
	if !recorded(lengths) {
		return valueNotRecorded
	}
	parts := make([]string, len(lengths))
	for i, v := range lengths {
		parts[i] = number(v)
	}
	return strings.Join(parts, " x ") + " mm"
}

func checkGeometry(a, b *Series) Check {
	issuesA, issuesB := otherIssues(a), otherIssues(b)
	check := Check{Code: CheckGeometry, Reference: issuesA, Value: issuesB}
	if issuesA == issuesNone && issuesB == issuesNone {
		check.Outcome, check.Statement = OutcomePass, "No other geometry issue is reported."
		return check
	}
	check.Outcome, check.Statement = OutcomeNote, "Geometry issues are reported; the measured volumes may be less exact."
	return check
}

const issuesNone = "none"

// otherIssues lists the issue codes that do not block, sorted and once each.
func otherIssues(s *Series) string {
	codes := slices.DeleteFunc(slices.Clone(s.GeometryIssues), isGapCode)
	if len(codes) == 0 {
		return issuesNone
	}
	slices.Sort(codes)
	return strings.Join(slices.Compact(codes), ", ")
}

func checkFrame(a, b string) Check {
	check := Check{Code: CheckFrameOfReference, Reference: orNotRecorded(a), Value: orNotRecorded(b)}
	if fold(a) != "" && fold(a) == fold(b) {
		check.Outcome, check.Statement = OutcomePass, "Both series use the same frame of reference."
		return check
	}
	check.Outcome, check.Statement = OutcomeNote, "The series do not share a recorded frame of reference, so positions cannot be matched."
	return check
}

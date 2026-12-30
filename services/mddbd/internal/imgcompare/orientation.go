package imgcompare

import (
	"math"
	"strings"
)

type vector [3]float64

// sliceAxes returns the row, column and perpendicular directions as unit
// vectors. It reports false when the cosines do not define a plane.
func sliceAxes(o [6]float64) ([3]vector, bool) {
	row, rowOK := unit(vector(o[:3]))
	column, columnOK := unit(vector(o[3:]))
	perpendicular, planeOK := unit(cross(row, column))
	return [3]vector{row, column, perpendicular}, rowOK && columnOK && planeOK
}

// unit scales v to length 1. Direction cosines are near 1 in length, so a
// vector shorter than 0.001 is missing data rather than a direction.
func unit(v vector) (vector, bool) {
	length := math.Hypot(math.Hypot(v[0], v[1]), v[2])
	if _, ok := usable(length); !ok || length < 1e-3 {
		return vector{}, false
	}
	return vector{v[0] / length, v[1] / length, v[2] / length}, true
}

func cross(a, b vector) vector {
	return vector{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// angle returns the angle between unit vectors in degrees. Atan2 stays exact
// for the small angles the limit is about, where acos loses digits.
func angle(a, b vector) float64 {
	c := cross(a, b)
	sine := math.Hypot(math.Hypot(c[0], c[1]), c[2])
	cosine := a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
	return math.Atan2(sine, cosine) * 180 / math.Pi
}

// checkOrientation compares the largest angle between matching axes. The
// perpendicular is included because a tilt about a diagonal moves the row and
// the column by less than the slice itself.
func checkOrientation(a, b [6]float64) Check {
	limit := float64(LimitOrientationDegrees)
	axesA, okA := sliceAxes(a)
	axesB, okB := sliceAxes(b)
	check := Check{
		Code: CheckOrientation, Reference: orientationText(a, okA), Value: orientationText(b, okB),
		Limit: &limit, Unit: unitDegrees,
	}
	check.Outcome, check.Statement = recordedOutcome("slice orientation", okA, okB, OutcomeSuppresses)
	if check.Statement != "" {
		return check
	}
	var largest float64
	for i := range axesA {
		largest = max(largest, angle(axesA[i], axesB[i]))
	}
	return check.withDifference("slice orientation", largest)
}

func orientationText(o [6]float64, ok bool) string {
	if !ok {
		return valueNotRecorded
	}
	parts := make([]string, len(o))
	for i, v := range o {
		parts[i] = number(v)
	}
	return strings.Join(parts, ", ")
}

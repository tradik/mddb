package volume

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// Codes Finalize puts into GeometryIssues. They depend on which slices are
// present, so it removes and measures them again each time; every other code
// belongs to the caller and is kept.
const (
	// IssueSliceGap: two neighbours are at least 1.5 times the usual distance
	// apart, so slices are probably missing between them.
	IssueSliceGap = "sliceGap"
	// IssueIrregularSpacing: a distance differs from the usual one by more
	// than 10 % and more than 0.1 mm, but is not a gap.
	IssueIrregularSpacing = "irregularSpacing"
	// IssueDuplicatePosition: two slices lie in the same place.
	IssueDuplicatePosition = "duplicatePosition"
)

const (
	gapFactor = 1.5
	// Positions are often rounded to 0.1 mm in the source, so a deviation of
	// that size is no evidence of anything.
	spacingTolerance    = 0.1
	spacingToleranceMm  = 0.1
	samePositionMm      = 0.001
	roundingAllowanceMm = 1e-6
)

// Finalize computes everything that follows from the slices: their positions
// and order, the origin, the slice spacing, the issue codes above and the
// totals. It does not modify slices or lists shared with another manifest.
func (m *Manifest) Finalize() {
	m.FormatVersion = ManifestVersion
	m.Slices = slices.Clone(m.Slices)
	if m.Geometry != nil {
		for i := range m.Slices {
			m.Slices[i].Position = dot(m.Slices[i].ImagePosition, m.Geometry.SliceNormal)
		}
	}
	slices.SortFunc(m.Slices, compareSlices)

	m.Totals = Totals{Slices: len(m.Slices)}
	for _, slice := range m.Slices {
		m.Totals.RawBytes += slice.RawBytes
		m.Totals.StoredBytes += slice.StoredBytes
	}
	m.measureGeometry()
}

func (m *Manifest) measureGeometry() {
	issues := slices.DeleteFunc(slices.Clone(m.GeometryIssues), isPositionIssue)
	m.SliceSpacing = 0
	if m.Geometry != nil && len(m.Slices) > 0 {
		geometry := *m.Geometry
		geometry.Origin = m.Slices[0].ImagePosition
		m.Geometry = &geometry

		var found []string
		m.SliceSpacing, found = measureSpacing(m.Slices)
		issues = append(issues, found...)
	}
	slices.Sort(issues)
	m.GeometryIssues = slices.Compact(issues)
}

func isPositionIssue(code string) bool {
	return code == IssueSliceGap || code == IssueIrregularSpacing || code == IssueDuplicatePosition
}

// measureSpacing returns the median distance between neighbours in ordered
// slices and the codes for the distances that do not fit it.
func measureSpacing(ordered []Slice) (spacing float64, issues []string) {
	var distances []float64
	for i := 1; i < len(ordered); i++ {
		distance := ordered[i].Position - ordered[i-1].Position
		if distance < samePositionMm {
			issues = append(issues, IssueDuplicatePosition)
			continue
		}
		distances = append(distances, distance)
	}
	if len(distances) == 0 {
		return 0, issues
	}
	slices.Sort(distances)
	// The lower median is a distance that occurs, even for two of them.
	spacing = distances[(len(distances)-1)/2]
	tolerance := max(spacing*spacingTolerance, spacingToleranceMm) + roundingAllowanceMm
	for _, distance := range distances {
		deviation := math.Abs(distance - spacing)
		switch {
		case deviation <= tolerance:
		case distance >= spacing*gapFactor:
			issues = append(issues, IssueSliceGap)
		default:
			issues = append(issues, IssueIrregularSpacing)
		}
	}
	return spacing, issues
}

// compareSlices orders by position; the hash decides between equal positions
// so that the order does not depend on the order of import.
func compareSlices(a, b Slice) int {
	return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.SopHash, b.SopHash))
}

func dot(a, b Vector) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cross(a, b Vector) Vector {
	return Vector{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

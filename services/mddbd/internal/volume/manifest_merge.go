package volume

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// ErrMergeMismatch reports two manifests that do not describe parts of one
// series.
var ErrMergeMismatch = errors.New("volume: manifests do not belong together")

// Direction components that differ by less than this, and spacings that differ
// by less than this fraction, are the same value with different rounding.
const mergeTolerance = 1e-3

// Merge returns the manifest of a series that was imported in two parts: the
// slices of both, where a slice of other replaces the one of m with the same
// hash. Both must have the same size, value format and geometry. Positions,
// spacing, issues and totals are measured again on the result.
//
// Statistics cannot be combined and are dropped, except when one of the two
// already describes exactly the resulting slices, as after a repeated import.
func (m Manifest) Merge(other Manifest) (Manifest, error) {
	if err := errors.Join(m.Validate(), other.Validate()); err != nil {
		return Manifest{}, err
	}
	if field := m.mismatch(other); field != "" {
		return Manifest{}, fmt.Errorf("%w: different %s", ErrMergeMismatch, field)
	}
	merged := m
	merged.Slices = unionSlices(m.Slices, other.Slices)
	merged.GeometryIssues = slices.Concat(m.GeometryIssues, other.GeometryIssues)
	if other.Window != nil {
		merged.Window = other.Window
	}
	merged.Finalize()
	merged.Statistics = statisticsFor(merged.Slices, other, m)
	// Two valid parts can still be too much together.
	if err := merged.Validate(); err != nil {
		return Manifest{}, err
	}
	return merged, nil
}

// unionSlices returns all of newer and those of older it does not replace.
func unionSlices(older, newer []Slice) []Slice {
	replaced := make(map[string]bool, len(newer))
	for _, slice := range newer {
		replaced[slice.SopHash] = true
	}
	union := slices.Clone(newer)
	for _, slice := range older {
		if !replaced[slice.SopHash] {
			union = append(union, slice)
		}
	}
	return union
}

// statisticsFor returns the statistics of the first source that has some and
// describes exactly these slices.
func statisticsFor(result []Slice, sources ...Manifest) *Statistics {
	for _, source := range sources {
		if source.Statistics != nil && slices.Equal(source.Slices, result) {
			return source.Statistics
		}
	}
	return nil
}

// mismatch names the first property that rules out a common series, or "".
func (m Manifest) mismatch(other Manifest) string {
	switch {
	case m.Modality != other.Modality:
		return "modality"
	case m.Rows != other.Rows || m.Cols != other.Cols:
		return "slice size"
	case m.BandRows != other.BandRows:
		return "band size"
	case m.BitsStored != other.BitsStored || m.Signed != other.Signed ||
		m.PhotometricInterpretation != other.PhotometricInterpretation:
		return "value format"
	case !samePixelSpacing(m.PixelSpacing, other.PixelSpacing):
		return "pixel spacing"
	case m.FrameOfReferenceUid != other.FrameOfReferenceUid:
		return "frame of reference"
	case !sameOrientation(m.Geometry, other.Geometry):
		return "orientation"
	}
	return ""
}

func samePixelSpacing(a, b *PixelSpacing) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Anatomical == b.Anatomical &&
		math.Abs(a.Row-b.Row) <= mergeTolerance*a.Row &&
		math.Abs(a.Col-b.Col) <= mergeTolerance*a.Col
}

func sameOrientation(a, b *Geometry) bool {
	if a == nil || b == nil {
		return a == b
	}
	return near(a.RowDirection, b.RowDirection, mergeTolerance) &&
		near(a.ColDirection, b.ColDirection, mergeTolerance)
}

func near(a, b Vector, tolerance float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > tolerance {
			return false
		}
	}
	return true
}

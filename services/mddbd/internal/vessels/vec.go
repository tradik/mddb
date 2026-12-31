package vessels

import (
	"cmp"
	"math"
	"slices"

	"mddb/internal/bodycomp/trunk"
)

func distance(a, b Vec) float64 { return trunk.Length(trunk.Minus(a, b)) }

func unit(a Vec) Vec { return trunk.Along(Vec{}, a, 1/max(trunk.Length(a), 1e-9)) }

func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// between is the point a part of the way from a to b.
func between(a, b Vec, part float64) Vec { return trunk.Along(a, trunk.Minus(b, a), part) }

// axes are two directions of length 1 at right angles to d and to each other.
func axes(d Vec) (u, v Vec) {
	helper := Vec{0, 0, 1}
	if math.Abs(d[2]) > 0.8 {
		helper = Vec{0, -1, 0}
	}
	u = unit(cross(d, helper))
	return u, cross(d, u)
}

// quantile is the value below which a part of the values lies, 0 without any.
func quantile[T cmp.Ordered](values []T, part float64) T {
	if len(values) == 0 {
		var none T
		return none
	}
	sorted := slices.Sorted(slices.Values(values))
	return sorted[min(len(sorted)-1, int(part*float64(len(sorted))))]
}

// spread is half the distance of the quartiles of values around their median.
func spread(values []float64) float64 {
	return (quantile(values, 0.75) - quantile(values, 0.25)) / 2
}

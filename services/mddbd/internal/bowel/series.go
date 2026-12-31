package bowel

import (
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// Series, Place, Box and Vec are those of package spine, so that one series and
// one viewer serve all measurements.
type (
	Series = spine.Series
	Place  = spine.Place
	Box    = spine.Box
	Range  = spine.Range
	Vec    = spine.Vec
)

func round1(v float64) float64 { return math.Round(v*10)/10 + 0 }

// locate gives a place in both coordinates.
func locate(g *trunk.Geometry, p Vec) Place {
	v := g.Voxel(p)
	return Place{
		Voxel: segment.Point{Slice: round1(v.Slice), Row: round1(v.Row), Column: round1(v.Column)},
		Mm:    Vec{round1(p[0]), round1(p[1]), round1(p[2])},
	}
}

// boxOf holds the voxels between two corners in the patient.
func boxOf(g *trunk.Geometry, low, high Vec) Box {
	b := g.Box(low, high)
	return Box{Slices: Range(b.Slices), Rows: Range(b.Rows), Columns: Range(b.Columns)}
}

func round2(v float64) float64 { return math.Round(v*100)/100 + 0 }

// squared is the square of the distance of two places, for loops over many.
func squared(a, b *Vec) float64 {
	x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return x*x + y*y + z*z
}

func distance(a, b Vec) float64 { return trunk.Length(trunk.Minus(a, b)) }

// unit is a direction of length 1, and the zero Vec for that.
func unit(v Vec) Vec {
	length := trunk.Length(v)
	if length == 0 {
		return Vec{}
	}
	return trunk.Along(Vec{}, v, 1/length)
}

// across are two directions at right angles to d and to each other.
func across(d Vec) (e1, e2 Vec) {
	other := Vec{0, 0, 1}
	if math.Abs(d[2]) > 0.8 {
		other = Vec{0, 1, 0}
	}
	e1 = unit(trunk.Along(other, d, -trunk.Dot(other, d)))
	return e1, Vec{d[1]*e1[2] - d[2]*e1[1], d[2]*e1[0] - d[0]*e1[2], d[0]*e1[1] - d[1]*e1[0]}
}

// median of values it may reorder, NaN without any.
func median(all []float64) float64 { return quantile(all, 0.5) }

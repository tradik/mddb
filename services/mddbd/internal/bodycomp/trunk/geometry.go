package trunk

import (
	"errors"
	"fmt"
	"math"

	"mddb/internal/segment"
	"mddb/internal/spine"
)

// Vec is a place or a direction in the axes of the patient, in mm: x to the
// left, y to the back, z to the head.
type Vec = spine.Vec

// Along is the point t times d away from p.
func Along(p, d Vec, t float64) Vec {
	return Vec{p[0] + t*d[0], p[1] + t*d[1], p[2] + t*d[2]}
}

// Minus is the way from b to a.
func Minus(a, b Vec) Vec { return Along(a, b, -1) }

// Dot is the scalar product.
func Dot(a, b Vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// Length is that of a vector.
func Length(a Vec) float64 { return math.Sqrt(Dot(a, a)) }

func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// The reasons of a refusal the packages have in common.
const (
	// ReasonNotCT: the values are not those of a CT.
	ReasonNotCT = "notCt"
	// ReasonGeometry: spacing and directions do not describe a volume.
	ReasonGeometry = "geometry"
	// ReasonTooLarge: the work needs more memory than allowed.
	ReasonTooLarge = "tooLarge"
	// ReasonNoBody: there is no trunk in the scan.
	ReasonNoBody = "noBody"
)

// ErrOptions marks options outside their documented range.
var ErrOptions = errors.New("invalid options")

// Refusal is the error for a series that gives no reliable measurements.
type Refusal struct {
	Reason, Message string
	// NeedBytes is the memory the series needs, with ReasonTooLarge.
	NeedBytes int64
}

func (r *Refusal) Error() string { return r.Message }

// RefuseSize refuses a series that needs more memory than it may have.
func RefuseSize(need, allowed int64) error {
	return &Refusal{ReasonTooLarge, fmt.Sprintf("the series needs %d MiB of memory, more than the %d MiB allowed", need>>20, allowed>>20), need}
}

// Refuse makes a refusal.
func Refuse(reason, format string, args ...any) error {
	return &Refusal{Reason: reason, Message: fmt.Sprintf(format, args...)}
}

// Geometry leads from voxels to places in the patient and back.
type Geometry struct {
	Dims   segment.Dims
	Origin Vec
	// Steps lead to the next slice, the next row and the next column.
	Steps   [3]Vec
	inverse [3]Vec
}

// NewGeometry checks a series and places its voxels.
func NewGeometry(s spine.Series) (*Geometry, error) {
	if s.Modality != "CT" {
		return nil, Refuse(ReasonNotCT, "the series is not a CT with values in HU")
	}
	g := &Geometry{Dims: s.Dims, Origin: s.Origin, Steps: [3]Vec{
		Along(Vec{}, s.SliceDirection, s.Spacing.Slice), Along(Vec{}, s.ColumnDirection, s.Spacing.Row), Along(Vec{}, s.RowDirection, s.Spacing.Column),
	}}
	volume := g.signedVolume()
	whole := s.Spacing.Slice * s.Spacing.Row * s.Spacing.Column
	// A gantry tilt leans the slices by up to 30 degrees. Directions closer to
	// one plane than that do not describe a volume.
	unknown := math.IsNaN(whole) || math.IsNaN(volume)
	if unknown || whole <= 0 || math.Abs(volume) <= whole/2 || math.IsInf(whole, 0) || segment.MaskBytes(s.Dims) == 0 {
		return nil, Refuse(ReasonGeometry, "the size, the spacing and the directions of the series do not describe a volume")
	}
	for i := range g.inverse {
		g.inverse[i] = Along(Vec{}, cross(g.Steps[(i+1)%3], g.Steps[(i+2)%3]), 1/volume)
	}
	return g, nil
}

func (g *Geometry) signedVolume() float64 { return Dot(g.Steps[0], cross(g.Steps[1], g.Steps[2])) }

// VoxelVolume is that of a voxel in mm³.
func (g *Geometry) VoxelVolume() float64 { return math.Abs(g.signedVolume()) }

// Place is the centre of a voxel; fractions lie between voxels.
func (g *Geometry) Place(slice, row, column float64) Vec {
	return Along(Along(Along(g.Origin, g.Steps[0], slice), g.Steps[1], row), g.Steps[2], column)
}

// Voxel is the inverse of Place.
func (g *Geometry) Voxel(p Vec) segment.Point {
	d := Minus(p, g.Origin)
	return segment.Point{Slice: Dot(d, g.inverse[0]), Row: Dot(d, g.inverse[1]), Column: Dot(d, g.inverse[2])}
}

// Extent is the size of a voxel along a direction of length 1, which is how much
// farther the voxel reaches than its centre, both ends together.
func (g *Geometry) Extent(direction Vec) float64 {
	return math.Hypot(math.Hypot(Dot(direction, g.Steps[0]), Dot(direction, g.Steps[1])), Dot(direction, g.Steps[2]))
}

// Largest is the longest side of a voxel.
func (g *Geometry) Largest() float64 {
	return max(Length(g.Steps[0]), Length(g.Steps[1]), Length(g.Steps[2]))
}

// Box holds the voxels between two corners in the patient, with one more on
// every side, inside the series. It is empty when they do not meet.
func (g *Geometry) Box(low, high Vec) segment.Box {
	inf := math.Inf(1)
	from, to := [3]float64{inf, inf, inf}, [3]float64{-inf, -inf, -inf}
	for corner := range 8 {
		p := low
		for axis := range p {
			if corner>>axis&1 == 1 {
				p[axis] = high[axis]
			}
		}
		v := g.Voxel(p)
		for axis, at := range [3]float64{v.Slice, v.Row, v.Column} {
			from[axis], to[axis] = min(from[axis], at), max(to[axis], at)
		}
	}
	limit := func(axis, n int) segment.Range {
		start := max(0, min(float64(n), math.Floor(from[axis])-1))
		end := max(start, min(float64(n), math.Ceil(to[axis])+2))
		return segment.Range{Start: int(start), End: int(end)}
	}
	return segment.Box{Slices: limit(0, g.Dims.Slices), Rows: limit(1, g.Dims.Rows), Columns: limit(2, g.Dims.Columns)}
}

// Ends are the lowest and the highest places of the voxels of the series.
func (g *Geometry) Ends() (low, high Vec) {
	low, high = g.Origin, g.Origin
	for corner := range 8 {
		p := g.Place(float64(corner&1*(g.Dims.Slices-1)), float64(corner>>1&1*(g.Dims.Rows-1)), float64(corner>>2*(g.Dims.Columns-1)))
		for axis := range p {
			low[axis], high[axis] = min(low[axis], p[axis]), max(high[axis], p[axis])
		}
	}
	return low, high
}

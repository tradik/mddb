package mesh

import (
	"cmp"
	"fmt"
	"math"
)

// Limits of the geometry. Coordinates are stored as float32, whose step at
// maxCoordinate is 0.00024 mm; together with minSpacing and minCrossing that
// keeps neighbouring vertices apart.
const (
	maxSide        = 4096
	maxSlices      = 20_000
	minSpacing     = 0.05
	maxSpacing     = 100.0
	maxCoordinate  = 4096.0
	directionSlack = 0.01
)

// prepare checks the input and fills in the defaults.
func prepare(volume Volume, opts Options) (Options, error) {
	if err := volume.Geometry.validate(); err != nil {
		return opts, err
	}
	if volume.Slices == nil {
		return opts, fmt.Errorf("%w: no slice reader", ErrOptions)
	}
	return opts.normalise(&volume.Geometry)
}

func (o Options) normalise(g *Geometry) (Options, error) {
	o.MaxInPlane = cmp.Or(o.MaxInPlane, DefaultMaxInPlane)
	o.MaxTriangles = cmp.Or(o.MaxTriangles, DefaultMaxTriangles)
	o.GapTolerance = cmp.Or(o.GapTolerance, DefaultGapTolerance)
	switch {
	case o.Min > o.Max || o.Min < math.MinInt16 || o.Max > math.MaxInt16:
		return o, fmt.Errorf("%w: interval %d..%d", ErrOptions, o.Min, o.Max)
	case o.MaxInPlane < MinMaxInPlane || o.MaxInPlane > MaxMaxInPlane:
		return o, fmt.Errorf("%w: MaxInPlane %d is not in %d..%d", ErrOptions, o.MaxInPlane, MinMaxInPlane, MaxMaxInPlane)
	case o.MaxTriangles < MinMaxTriangles || o.MaxTriangles > MaxMaxTriangles:
		return o, fmt.Errorf("%w: MaxTriangles %d is not in %d..%d", ErrOptions, o.MaxTriangles, MinMaxTriangles, MaxMaxTriangles)
	case math.IsNaN(o.GapTolerance) || o.GapTolerance < 1 || math.IsInf(o.GapTolerance, 0):
		return o, fmt.Errorf("%w: GapTolerance %g is below 1 or not finite", ErrOptions, o.GapTolerance)
	}
	for _, axis := range []struct {
		name   string
		size   int
		chosen *Range
	}{
		{"slices", len(g.Positions), &o.Box.Slices},
		{"rows", g.Rows, &o.Box.Rows},
		{"cols", g.Cols, &o.Box.Cols},
	} {
		if *axis.chosen == (Range{}) {
			axis.chosen.End = axis.size
		}
		if r := *axis.chosen; r.Start < 0 || r.Start >= r.End || r.End > axis.size {
			return o, fmt.Errorf("%w: box %s %d..%d of %d", ErrOptions, axis.name, r.Start, r.End, axis.size)
		}
	}
	return o, nil
}

func (g *Geometry) validate() error {
	if g.Rows < 1 || g.Rows > maxSide || g.Cols < 1 || g.Cols > maxSide {
		return fmt.Errorf("%w: %d×%d samples per slice, allowed 1..%d", ErrGeometry, g.Rows, g.Cols, maxSide)
	}
	if n := len(g.Positions); n < 2 || n > maxSlices {
		return fmt.Errorf("%w: %d slices, allowed 2..%d", ErrGeometry, n, maxSlices)
	}
	if !validSpacing(g.RowSpacing) || !validSpacing(g.ColSpacing) {
		return fmt.Errorf("%w: pixel spacing %g×%g mm", ErrGeometry, g.RowSpacing, g.ColSpacing)
	}
	if err := g.validateDirections(); err != nil {
		return err
	}
	if err := g.validatePositions(); err != nil {
		return err
	}
	return g.validateExtent()
}

func validSpacing(mm float64) bool { return mm >= minSpacing && mm <= maxSpacing }

// isNear reports whether a number is at most slack from another. It is false for NaN.
func isNear(a, b, slack float64) bool { return math.Abs(a-b) <= slack }

func (g *Geometry) validateDirections() error {
	row, col, normal := g.RowDirection, g.ColDirection, g.Normal
	for _, unit := range []float64{dot(row, row), dot(col, col), dot(normal, normal)} {
		if !isNear(unit, 1, directionSlack) {
			return fmt.Errorf("%w: a direction is not a unit vector", ErrGeometry)
		}
	}
	for _, zero := range []float64{dot(row, col), dot(row, normal), dot(col, normal)} {
		if !isNear(zero, 0, directionSlack) {
			return fmt.Errorf("%w: the directions are not perpendicular", ErrGeometry)
		}
	}
	return nil
}

func (g *Geometry) validatePositions() error {
	direction := g.stackDirection()
	for i := 1; i < len(g.Positions); i++ {
		if step := direction * (g.Positions[i] - g.Positions[i-1]); math.IsNaN(step) || step < minSpacing {
			return fmt.Errorf("%w: slices %d and %d are out of order or closer than %g mm", ErrGeometry, i-1, i, minSpacing)
		}
	}
	return nil
}

// validateExtent checks the corners of the volume, which bound every vertex to
// within one voxel.
func (g *Geometry) validateExtent() error {
	x := float64(g.Cols-1) * g.ColSpacing
	y := float64(g.Rows-1) * g.RowSpacing
	z := g.Positions[len(g.Positions)-1] - g.Positions[0]
	for corner := range cubeCorners {
		point := g.world(x*float64(corner&1), y*float64(corner>>1&1), z*float64(corner>>2))
		for _, coordinate := range point {
			if !isNear(coordinate, 0, maxCoordinate) {
				return fmt.Errorf("%w: the volume reaches beyond %g mm from the frame origin", ErrGeometry, maxCoordinate)
			}
		}
	}
	return nil
}

// stackDirection is 1 when the slices ascend along the normal, otherwise -1.
func (g *Geometry) stackDirection() float64 {
	if g.Positions[1] < g.Positions[0] {
		return -1
	}
	return 1
}

// leftHanded reports whether column, row and slice index form a left-handed
// frame, in which the case table's triangles face inwards.
func (g *Geometry) leftHanded() bool {
	return g.stackDirection()*dot(cross(g.RowDirection, g.ColDirection), g.Normal) < 0
}

// world maps millimetres along the row, column and normal directions, counted
// from the first sample, to the patient frame.
func (g *Geometry) world(x, y, z float64) Vec3 {
	var point Vec3
	for i := range point {
		point[i] = g.Origin[i] + x*g.RowDirection[i] + y*g.ColDirection[i] + z*g.Normal[i]
	}
	return point
}

func dot(a, b Vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b Vec3) Vec3 {
	return Vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

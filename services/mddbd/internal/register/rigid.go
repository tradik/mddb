// Package register lays the same organ from two scans of a subject on each
// other and compares the outlines.
//
// An organ moves as a whole between two scans, with the breath and with how the
// person lies, and turns a little. So the movement is rigid: a rotation and a
// translation, no change of size, which would hide the growth the comparison is
// for. It is found from the outlines alone, which works with and without
// contrast agent.
//
// Fit starts from several positions: the centres on each other, the lower ends
// on each other, and small turns about each axis. From each it moves the
// surface of one organ towards that of the other, with the field of distances
// to the surface in place of pairs of points, and keeps the best. Parts at the
// end of a scan are left out: there the outline is that of the scan.
package register

import "math"

// Vec is a point or a direction in mm, in the axes of a patient: x to the left,
// y to the back, z to the head.
type Vec = [3]float64

func add(a, b Vec) Vec { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func sub(a, b Vec) Vec { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func scaled(a Vec, by float64) Vec { return Vec{a[0] * by, a[1] * by, a[2] * by} }

func dot(a, b Vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func length(a Vec) float64 { return math.Sqrt(dot(a, a)) }

// Rigid is a movement: a rotation, by its rows, and then a translation.
type Rigid struct {
	Turn [3]Vec
	Move Vec
}

// Identity moves nothing.
func Identity() Rigid { return Rigid{Turn: [3]Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}} }

// Apply moves a point.
func (r Rigid) Apply(p Vec) Vec { return add(r.Direction(p), r.Move) }

// Direction turns a direction.
func (r Rigid) Direction(p Vec) Vec {
	return Vec{dot(r.Turn[0], p), dot(r.Turn[1], p), dot(r.Turn[2], p)}
}

// Inverse is the movement back.
func (r Rigid) Inverse() Rigid {
	var back Rigid
	for i := range 3 {
		for j := range 3 {
			back.Turn[i][j] = r.Turn[j][i]
		}
	}
	back.Move = scaled(back.Direction(r.Move), -1)
	return back
}

// Then is r followed by next.
func (r Rigid) Then(next Rigid) Rigid {
	var both Rigid
	for i := range 3 {
		for j := range 3 {
			both.Turn[i][j] = dot(next.Turn[i], Vec{r.Turn[0][j], r.Turn[1][j], r.Turn[2][j]})
		}
	}
	both.Move = next.Apply(r.Move)
	return both
}

// Matrix is the movement as 4×4 numbers, row by row.
func (r Rigid) Matrix() [16]float64 {
	var m [16]float64
	for i := range 3 {
		copy(m[4*i:], r.Turn[i][:])
		m[4*i+3] = r.Move[i]
	}
	m[15] = 1
	return m
}

// Degrees is the angle of the rotation.
func (r Rigid) Degrees() float64 {
	trace := r.Turn[0][0] + r.Turn[1][1] + r.Turn[2][2]
	return math.Acos(max(-1, min(1, (trace-1)/2))) * 180 / math.Pi
}

// Turning rotates about the axis through centre, by the length of turn in
// radians.
func Turning(turn, centre Vec) Rigid {
	angle := length(turn)
	r := Identity()
	if angle > 0 {
		axis := scaled(turn, 1/angle)
		sin, cos := math.Sincos(angle)
		for i := range 3 {
			unit := Vec{}
			unit[i] = 1
			// The images of the unit vectors are the columns.
			image := add(add(scaled(unit, cos), scaled(cross(axis, unit), sin)), scaled(axis, dot(axis, unit)*(1-cos)))
			for j := range 3 {
				r.Turn[j][i] = image[j]
			}
		}
	}
	r.Move = sub(centre, r.Direction(centre))
	return r
}

// Distance is that between two places.
func Distance(a, b Vec) float64 { return length(sub(a, b)) }

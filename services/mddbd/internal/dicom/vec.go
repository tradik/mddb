package dicom

import "math"

// vec3 is a point or direction in the patient coordinate system, in millimetres.
type vec3 [3]float64

func (a vec3) dot(b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a vec3) length() float64 { return math.Sqrt(a.dot(a)) }

func (a vec3) scale(f float64) vec3 { return vec3{a[0] * f, a[1] * f, a[2] * f} }

func (a vec3) add(b vec3) vec3 { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a vec3) sub(b vec3) vec3 { return a.add(b.scale(-1)) }

func (a vec3) cross(b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// near says whether two number lists agree within tolerance.
func near(a, b []float64, tolerance float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > tolerance {
			return false
		}
	}
	return true
}

// plane is where a slice lies in the patient.
type plane struct {
	origin, row, column, normal vec3
}

const (
	// unitTolerance is how far direction cosines may be from unit length and
	// from a right angle: files round them.
	unitTolerance = 0.05
	// maxPosition is far outside any scanner; beyond it a value is garbage.
	maxPosition = 1e6
)

// planeOf returns the plane of a slice (PS3.3 section C.7.6.2.1.1), if the file
// gives a usable one.
func planeOf(t *Technical) (plane, bool) {
	if t.ImagePositionPatient == nil || t.ImageOrientationPatient == nil {
		return plane{}, false
	}
	o := t.ImageOrientationPatient
	p := plane{origin: *t.ImagePositionPatient, row: vec3(o[:3]), column: vec3(o[3:])}
	p.normal = p.row.cross(p.column)
	for _, v := range p.origin {
		if math.Abs(v) > maxPosition {
			return plane{}, false
		}
	}
	size := []float64{p.row.length(), p.column.length(), p.normal.length()}
	if !near(size, []float64{1, 1, 1}, unitTolerance) {
		return plane{}, false
	}
	p.normal = p.normal.scale(1 / p.normal.length())
	return p, true
}

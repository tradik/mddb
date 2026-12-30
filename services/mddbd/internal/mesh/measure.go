package mesh

import "math"

// measure fills in the normals and the bounding box and returns the area and
// the enclosed volume.
func (m *Mesh) measure() (area, volume float64) {
	if len(m.Indices) == 0 {
		return 0, 0
	}
	m.bound()
	m.Normals = make([]float32, len(m.Positions))
	// The volume is summed around a point of the surface: far from the frame
	// origin the tetrahedra would be huge and cancel badly.
	centre := m.position(0)
	for i := 0; i < len(m.Indices); i += 3 {
		corners := m.Indices[i : i+3]
		a, b, c := m.position(corners[0]), m.position(corners[1]), m.position(corners[2])
		// Twice the area, pointing outwards.
		face := cross(sub(b, a), sub(c, a))
		area += math.Sqrt(dot(face, face)) / 2
		volume += dot(sub(a, centre), face) / 6
		for _, corner := range corners {
			for axis := range face {
				m.Normals[3*int(corner)+axis] += float32(face[axis])
			}
		}
	}
	for i := 0; i < len(m.Normals); i += 3 {
		normalise(m.Normals[i : i+3])
	}
	return area, volume
}

// bound computes the bounding box of a mesh with at least one vertex.
func (m *Mesh) bound() {
	m.BoundsMin = [3]float32(m.Positions)
	m.BoundsMax = m.BoundsMin
	for i, coordinate := range m.Positions {
		axis := i % 3
		m.BoundsMin[axis] = min(m.BoundsMin[axis], coordinate)
		m.BoundsMax[axis] = max(m.BoundsMax[axis], coordinate)
	}
}

func (m *Mesh) position(index uint32) Vec3 {
	at := 3 * int(index)
	return Vec3{float64(m.Positions[at]), float64(m.Positions[at+1]), float64(m.Positions[at+2])}
}

// normalise scales v to length one. Opposite faces can cancel out exactly; any
// direction is right there, but glTF requires a unit vector.
func normalise(v []float32) {
	length := math.Sqrt(float64(v[0])*float64(v[0]) + float64(v[1])*float64(v[1]) + float64(v[2])*float64(v[2]))
	if length == 0 {
		v[2] = 1
		return
	}
	for i := range v {
		v[i] = float32(float64(v[i]) / length)
	}
}

func sub(a, b Vec3) Vec3 { return Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

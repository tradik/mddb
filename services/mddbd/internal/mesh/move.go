package mesh

// Move takes every vertex to another place; turn does the same for directions.
// Together they must be a movement of the whole surface.
func (m *Mesh) Move(place, turn func([3]float64) [3]float64) {
	each := func(values []float32, change func([3]float64) [3]float64) {
		for i := 0; i < len(values); i += 3 {
			to := change([3]float64{float64(values[i]), float64(values[i+1]), float64(values[i+2])})
			for a, v := range to {
				values[i+a] = float32(v)
			}
		}
	}
	each(m.Positions, place)
	each(m.Normals, turn)
	for i, v := range m.Positions {
		if i < 3 {
			m.BoundsMin[i], m.BoundsMax[i] = v, v
			continue
		}
		m.BoundsMin[i%3], m.BoundsMax[i%3] = min(m.BoundsMin[i%3], v), max(m.BoundsMax[i%3], v)
	}
}

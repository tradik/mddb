package bowel

import (
	"math"
	"mddb/internal/bodycomp/trunk"
)

// centres takes the middle of the trunk in every plane, smoothed over the height
// so that rays of planes above each other meet the same part.
func (r *ring) centres() {
	sums := make([][3]float64, r.Grid.NZ)
	for z := range sums {
		for i, in := range r.Grid.Layer(r.Body, z) {
			if in {
				x, y := r.Cell(i)
				sums[z][0], sums[z][1], sums[z][2] = sums[z][0]+x, sums[z][1]+y, sums[z][2]+1
			}
		}
		r.valid[z] = !r.Legs[z] && sums[z][2]*r.Grid.Size[0]*r.Grid.Size[1]/100 >= leastTrunkCm2
	}
	for z := range sums {
		if r.valid[z] {
			sum := r.sumAround(sums, z)
			r.centre[z] = [2]float64{sum[0] / sum[2], sum[1] / sum[2]}
		}
	}
}

// sumAround adds up the sums of the planes of the trunk around one.
func (r *ring) sumAround(sums [][3]float64, z int) (sum [3]float64) {
	const reach = 6 // planes
	for near := max(0, z-reach); near < min(len(sums), z+reach+1); near++ {
		if !r.valid[near] {
			continue
		}
		for i := range sum {
			sum[i] += sums[near][i]
		}
	}
	return sum
}

// leastTrunkCm2 is less than the area of the trunk of an adult.
const leastTrunkCm2 = 200

// along is the place on a ray at a distance from the centre.
func (r *ring) along(z, ray int, radius float64) Vec {
	sin, cos := math.Sincos(2 * math.Pi * float64(ray) / rays)
	return Vec{r.centre[z][0] + radius*sin, r.centre[z][1] - radius*cos, r.Height(z)}
}

// sample is the value of a plane at a distance from its centre, and whether that
// is inside the trunk.
func (r *ring) sample(z, ray int, radius float64) (hu float64, in bool) {
	i, ok := r.At(r.along(z, ray, radius))
	if !ok {
		return trunk.AirHu, false
	}
	return float64(r.Values[i]), r.Body[i]
}

// measure finds the outer side: from the skin inwards the first part of the
// layer that is thick enough.
func (r *ring) measure(z int, softHu float64) {
	step := r.Grid.Size[0] / 2
	for ray := range rays {
		skin := math.Hypot(float64(r.Grid.NX)*r.Grid.Size[0], float64(r.Grid.NY)*r.Grid.Size[1])
		for skin > 0 {
			if _, in := r.sample(z, ray, skin); in {
				break
			}
			skin -= step
		}
		r.skin[z][ray] = max(1, skin)
		run := 0.0
		for radius := skin - skinDeep; radius > 0; radius -= step {
			if hu, _ := r.sample(z, ray, radius); hu < softHu {
				run = 0
				continue
			}
			if run += step; run >= leastLayerMm {
				r.outer[z][ray] = radius + run
				break
			}
		}
	}
}

const (
	// Bones come within boneDeepMm of the outer side of the layer, or lie more than
	// spineBackMm behind the middle and at most spineSideMm beside it, with at least
	// boneShare of their cells. Bowel with contrast agent lies deeper.
	boneDeepMm               = 8
	spineSideMm, spineBackMm = 30, 30
	boneShare                = 0.05
	leastBonePart            = 20 // cells
)

// bony are the cells of the bones, without contrast agent.
func (r *ring) bony() []bool {
	set, out := make([]bool, len(r.Values)), make([]bool, len(r.Values))
	for i, v := range r.Values {
		set[i] = v >= boneHu && r.Body[i]
	}
	size := r.Grid.NX * r.Grid.NY
	for _, part := range r.Grid.Components(set, leastBonePart) {
		n := 0
		for _, i := range part {
			z := int(i) / size
			x, y := r.Cell(int(i) % size)
			_, outer, ok := r.depth(Vec{x, y, r.Height(z)})
			dx, dy := x-r.centre[z][0], y-r.centre[z][1]
			if ok && (outer <= boneDeepMm || math.Abs(dx) <= spineSideMm && dy >= spineBackMm) {
				n++
			}
		}
		for _, i := range part {
			out[i] = float64(n) >= boneShare*float64(len(part))
		}
	}
	return out
}

// thickness puts the thickness of the layer into inner.
func (r *ring) thickness(z int, softHu float64, bony []bool) {
	step := r.Grid.Size[0] / 2
	for ray := range rays {
		from := r.outer[z][ray] - step
		radius := from
		for ; radius > max(0, from-mostLayerMm); radius -= step {
			if hu, _ := r.sample(z, ray, radius); hu < softHu {
				break
			}
		}
		// In the pelvis and beside the column the bones are the border.
		for near := float64(centreMm); near < radius; near += step {
			if i, ok := r.At(r.along(z, ray, near)); ok && bony[i] {
				radius = near
			}
		}
		r.inner[z][ray] = from - radius
	}
}

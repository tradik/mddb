package aorta

import "math"

const (
	// rays is the number of directions in which a cross-section is sampled.
	rays = 72
	// radiusStep is the distance in mm of the samples on a ray.
	radiusStep = 0.5
	// thick is half the length in mm of the vessel a cross-section is averaged
	// over, against the noise.
	thick = 2
)

var rayDirections = func() (out [rays][2]float64) {
	for i := range out {
		out[i][1], out[i][0] = math.Sincos(2 * math.Pi * float64(i) / rays)
	}
	return out
}()

// patch is a cross-section sampled on rays from its middle.
type patch struct {
	n      int // samples on a ray
	values []float64
	// ends is the first sample on a ray that is outside the scan.
	ends [rays]int
}

func (p *patch) ray(i int) []float64 { return p.values[i*p.n : (i+1)*p.n] }

// patchAt samples the cross-section of a frame up to a radius in mm.
func (f *field) patchAt(at *frame, reach float64) *patch {
	p := &patch{n: int(reach/radiusStep) + 1}
	p.values = make([]float64, rays*p.n)
	for i, d := range rayDirections {
		step := at.left.times(d[0] * radiusStep).plus(at.front.times(d[1] * radiusStep))
		p.ends[i] = f.row(p.ray(i), at.origin, step, at.along)
	}
	return p
}

// metalValue is the value in HU from which on a voxel is metal.
const metalValue = 2200

// noBlood is the value up to which a sample is gas or fat.
const noBlood = -50

// middle is the mean value up to a radius in mm around the middle, without gas.
func (p *patch) middle(radius float64) float64 {
	var sum, weights float64
	for i := range rays {
		for k, v := range p.ray(i)[:min(p.n, int(radius/radiusStep)+1)] {
			if v > noBlood {
				w := float64(k) + 0.25 // a ring farther out is longer
				sum, weights = sum+w*v, weights+w
			}
		}
	}
	return sum / max(weights, 1)
}

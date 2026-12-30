package volume

import "math"

// noise is a small deterministic generator (splitmix64), so that every run and
// every platform sees the same samples.
type noise uint64

func (n *noise) next() uint64 {
	*n += 0x9e3779b97f4a7c15
	z := uint64(*n)
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (n *noise) unit() float64 { return float64(n.next()>>11) / (1 << 53) }

// gauss returns a normal deviate with standard deviation 1.
func (n *noise) gauss() float64 {
	return math.Sqrt(-2*math.Log(1-n.unit())) * math.Cos(2*math.Pi*n.unit())
}

func fill(rows, cols int, value func(row, col int) uint16) []uint16 {
	out := make([]uint16, rows*cols)
	for i := range out {
		out[i] = value(i/cols, i%cols)
	}
	return out
}

func randomBand(rows, cols int) []uint16 {
	var n noise
	return fill(rows, cols, func(int, int) uint16 { return uint16(n.next() >> 48) })
}

// ctLike draws a synthetic cross-section stored with an offset of 1024: an
// empty surround, an ellipse of soft material with a slow gradient, two
// low-density regions and one dense disc. deviation is the noise in value
// units; padded leaves the area outside the scan circle constant, as many
// reconstructions do.
func ctLike(rows, cols int, deviation float64, padded bool) []uint16 {
	n := noise(1)
	return fill(rows, cols, func(row, col int) uint16 {
		y := 2*float64(row)/float64(rows) - 1
		x := 2*float64(col)/float64(cols) - 1
		if padded && x*x+y*y > 1 {
			return 0
		}
		value := 24.0
		switch {
		case ellipse(x, y+0.35, 0.10, 0.10):
			value = 1700 + 200*x
		case ellipse(x-0.33, y, 0.22, 0.38), ellipse(x+0.33, y, 0.22, 0.38):
			value = 170 + 30*y
		case ellipse(x, y, 0.80, 0.60):
			value = 1070 + 25*x - 15*y
		}
		return uint16(math.Max(0, math.Round(value+deviation*n.gauss())))
	})
}

func ellipse(x, y, radiusX, radiusY float64) bool {
	return x*x/(radiusX*radiusX)+y*y/(radiusY*radiusY) <= 1
}

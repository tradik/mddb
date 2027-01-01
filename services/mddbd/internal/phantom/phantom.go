// Package phantom draws the trunk of an adult as CT values: skin, fat, muscle,
// spine, ribs, lungs, pelvis and organs of known size and place. It serves the
// tests of the packages that read a scan of the abdomen.
package phantom

import (
	"context"
	"math"
	"math/rand/v2"
)

// The organs, named as in package locate.
const (
	Liver       = "liver"
	Spleen      = "spleen"
	LeftKidney  = "leftKidney"
	RightKidney = "rightKidney"
	Gallbladder = "gallbladder"
)

// Body is a drawn trunk in the axes of the patient, in mm: x to the left from
// the spine, y to the back, z to the head from the lowest lung.
type Body struct {
	Density map[string]float64
	// Missing organs are drawn as fat.
	Missing map[string]bool
	// Low and High are the ends of the scan along z.
	Low, High float64
	Lungs     bool
	Spine     bool
	// Noise is its standard deviation in HU.
	Noise float64
	// Extra draws over the organs; ok says that it did.
	Extra func(x, y, z float64) (hu float64, ok bool)
}

// Ellipsoid is a shape along the axes of the patient, in mm.
type Ellipsoid struct{ Centre, Radius [3]float64 }

func (e Ellipsoid) Holds(x, y, z float64) bool {
	var sum float64
	for i, v := range [3]float64{x, y, z} {
		d := (v - e.Centre[i]) / e.Radius[i]
		sum += d * d
	}
	return sum <= 1
}

func (e Ellipsoid) VolumeMl() float64 {
	return 4 * math.Pi / 3 * e.Radius[0] * e.Radius[1] * e.Radius[2] / 1000
}

// Organs are their shapes.
var Organs = map[string]Ellipsoid{
	Liver:       {[3]float64{-62, -55, 15}, [3]float64{85, 68, 62}},
	Spleen:      {[3]float64{112, -10, 10}, [3]float64{24, 42, 55}},
	LeftKidney:  {[3]float64{68, -20, -72}, [3]float64{29, 26, 55}},
	RightKidney: {[3]float64{-68, -10, -80}, [3]float64{29, 26, 55}},
	Gallbladder: {[3]float64{-50, -92, -52}, [3]float64{16, 20, 30}},
}

// Plain is a scan without contrast agent.
func Plain() *Body {
	return &Body{
		Density: map[string]float64{Liver: 58, Spleen: 48, LeftKidney: 32, RightKidney: 32, Gallbladder: 8},
		Low:     -230, High: 120, Lungs: true, Spine: true, Noise: 12,
	}
}

// Contrasted is one with contrast agent in the portal venous phase.
func Contrasted() *Body {
	b := Plain()
	b.Density = map[string]float64{Liver: 110, Spleen: 128, LeftKidney: 190, RightKidney: 190, Gallbladder: 8}
	return b
}

// at is the value at a place without noise.
func (b *Body) at(x, y, z float64) float64 {
	skin := math.Hypot(x/165, (y+45)/115)
	if skin > 1 {
		return -1000
	}
	if b.Extra != nil {
		if hu, ok := b.Extra(x, y, z); ok {
			return hu
		}
	}
	if b.Spine && math.Hypot(x, y) < 20 {
		return 320
	}
	// The iliac wings, and ribs that are too small for them.
	if z < -170 && math.Abs(x) > 80 && math.Abs(x) < 140 && math.Abs(y+20+math.Abs(x)/4) < 10 {
		return 500
	}
	// The gallbladder first: it lies in a hollow of the liver.
	for _, organ := range []string{Gallbladder, Liver, Spleen, LeftKidney, RightKidney} {
		if !b.Missing[organ] && Organs[organ].Holds(x, y, z) {
			return b.Density[organ]
		}
	}
	return b.tissue(x, y, z)
}

// tissue is the value between the organs and the bones.
func (b *Body) tissue(x, y, z float64) float64 {
	switch wall := math.Hypot(x/150, (y+45)/100); {
	case wall > 1.08:
		return -100
	case wall > 1:
		return 55 // muscle
	case b.Lungs && (z > 60 || z > 0 && y > 0):
		return -850
	case math.Abs(math.Abs(x)-34) < 14 && math.Abs(y) < 14 && z < -60:
		return 55 // psoas
	}
	return -100
}

// Lying are the directions of rising columns, rows and slices.
type Lying [3][3]float64

var (
	Supine    = Lying{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	Prone     = Lying{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	OnTheSide = Lying{{0, 1, 0}, {-1, 0, 0}, {0, 0, 1}}
	FeetFirst = Lying{{-1, 0, 0}, {0, 1, 0}, {0, 0, -1}}
)

// Scan is a scanned body.
type Scan struct {
	Slices, Rows, Columns int
	// Slice and InPlane are the size of a voxel in mm.
	Slice, InPlane float64
	// How are the directions of rising columns, rows and slices.
	How Lying
	// Origin is the centre of the first voxel in the axes of the body.
	Origin [3]float64
	Values []int16
}

// Half is half the side of the scanned field in mm that shows all of the body.
const Half = 180

// Scan draws the body with voxels of the given size in a square field of 2·half
// mm.
func (b *Body) Scan(how Lying, inPlane, slice, half float64) *Scan {
	side := int(2 * half / inPlane)
	s := &Scan{Slices: int((b.High - b.Low) / slice), Rows: side, Columns: side, Slice: slice, InPlane: inPlane, How: how}
	s.Values = make([]int16, s.Slices*side*side)
	middle := [3]float64{0, -45, (b.Low + b.High) / 2}
	s.Origin = s.place(middle, 0)
	random := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- reproducible test data
	for i := range s.Values {
		p := s.place(middle, i)
		s.Values[i] = int16(b.at(p[0], p[1], p[2]) + b.Noise*random.NormFloat64())
	}
	return s
}

// place is the centre of voxel i of a scan around middle.
func (s *Scan) place(middle [3]float64, i int) [3]float64 {
	steps := [3]float64{
		(float64(i%s.Columns) - float64(s.Columns-1)/2) * s.InPlane,
		(float64(i/s.Columns%s.Rows) - float64(s.Rows-1)/2) * s.InPlane,
		(float64(i/(s.Rows*s.Columns)) - float64(s.Slices-1)/2) * s.Slice,
	}
	for axis, step := range steps {
		for a := range middle {
			middle[a] += step * s.How[axis][a]
		}
	}
	return middle
}

// ReadSlice delivers one slice.
func (s *Scan) ReadSlice(ctx context.Context, index int, dst []int16) error {
	size := s.Rows * s.Columns
	copy(dst, s.Values[index*size:(index+1)*size])
	return ctx.Err()
}

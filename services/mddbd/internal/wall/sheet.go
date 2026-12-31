package wall

import (
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
)

const (
	// arcRays is how far to each side of the front the layer is looked at: 105
	// degrees. Behind that lie the muscles of the back, with gaps between them that
	// only fat fills in everyone.
	arcRays = 210
	across  = 2*arcRays + 1
	// inwards and outwards are how far from the expected course in mm the sheet
	// reaches. A layer under more fat than that is seen as far as it goes.
	inwards, outwards = 35, 110
	// rowMm is the least distance of the rows of the sheet along the patient.
	rowMm = 2.0
	// slabMm is the height of the series that is in memory at once.
	slabMm = 40.0
)

// sheet is the wall unrolled: x runs around the patient, from the right side
// over the front to the left, y from the inside to the outside in steps of 1 mm,
// and z to the head. In it the layer is flat, so an opening is a hole in a plane
// and what lies beyond it sticks out of that plane.
type sheet struct {
	*baseline
	grid cells.Grid
	hu   []int16
	// low is the height of the first row.
	low    float64
	middle [][2]float64
	// radius is that of the expected course, by row and x.
	radius []float64
	// top is how far outside the expected course the skin lies.
	top []float64
	// edge is how far outside the expected course the outer side of the layer
	// lies, seen where it shows there itself.
	edge []float64
	seen []bool
	// skipped says why a place was not looked at, 0 for one that was.
	skipped []uint8
	// hollow are the places in the umbilicus, nil without one. The skin lies on the
	// layer there, and its thickness is still that of the layer.
	hollow []bool
}

func rayOf(x int) int { return (x - arcRays + rays) % rays }

// at is the number of a place on the sheet, without its depth.
func (s *sheet) at(x, z int) int { return z*across + x }

// cell is the number of a cell; depth is in mm from the expected course.
func (s *sheet) cell(x, depth, z int) int { return s.grid.Index(x, depth+inwards, z) }

func (s *sheet) height(z int) float64 { return s.low + float64(z)*s.grid.Size[2] }

// place is a point of the sheet in the patient.
func (s *sheet) place(x int, depth float64, z int) Vec {
	dx, dy := direction(rayOf(x))
	r := s.radius[s.at(x, z)] + depth
	return Vec{s.middle[z][0] + r*dx, s.middle[z][1] + r*dy, s.height(z)}
}

// sheetBytes is the memory of a sheet: its values, and the marks of a cell while
// protrusions are looked for.
func sheetBytes(heightMm, step float64) int64 {
	return int64(across*(inwards+outwards+1)) * (int64(heightMm/step) + 1) * 4
}

// newSheet reads the wall between two heights.
func (b *baseline) newSheet(ctx context.Context, series Series, low, high, sliceMm float64) (*sheet, error) {
	s := &sheet{baseline: b, low: low}
	step := max(rowMm, sliceMm)
	nz := int((high-low)/step) + 1
	s.middle = make([][2]float64, nz)
	flat := across * nz
	s.radius, s.top, s.edge = make([]float64, flat), make([]float64, flat), make([]float64, flat)
	s.seen, s.skipped = make([]bool, flat), make([]uint8, flat)
	s.grid = cells.Grid{NX: across, NZ: nz, Size: [3]float64{0, 1, step}}
	most, sum := 0.0, 0.0
	for z := range nz {
		s.course(z)
		for x := range across {
			most, sum = max(most, s.top[s.at(x, z)]), sum+s.radius[s.at(x, z)]
		}
	}
	// The width of a cell differs with the radius. The mean serves for distances;
	// sizes and volumes are measured in the patient.
	s.grid.Size[0] = sum / float64(flat) * 2 * math.Pi / rays
	s.grid.NY = inwards + 1 + int(min(outwards, math.Ceil(most)))
	s.hu = make([]int16, s.grid.Count())
	rows := max(1, int(slabMm/step))
	for from := 0; from < nz; from += rows {
		if err := s.readRows(ctx, series, from, min(nz, from+rows)); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// course fills in the expected course and the skin of a row, between the planes
// of the survey beside it.
func (s *sheet) course(z int) {
	at := (s.height(z) - s.First[2]) / s.Grid.Size[2]
	below := max(0, min(s.Grid.NZ-1, int(at)))
	above := min(s.Grid.NZ-1, below+1)
	if !s.valid[above] {
		above = below
	}
	if !s.valid[below] {
		below = above
	}
	part := at - math.Floor(at)
	between := func(a, b float64) float64 { return a + part*(b-a) }
	s.middle[z] = [2]float64{between(s.centre[below][0], s.centre[above][0]), between(s.centre[below][1], s.centre[above][1])}
	for x := range across {
		ray, i := rayOf(x), s.at(x, z)
		s.radius[i] = between(s.outer[below][ray], s.outer[above][ray])
		s.top[i] = max(0, between(s.skin[below][ray], s.skin[above][ray])-s.radius[i])
	}
}

// readRows samples some rows from the series.
func (s *sheet) readRows(ctx context.Context, series Series, from, to int) error {
	low, high := s.Ends()
	step := s.grid.Size[2]
	low[2], high[2] = s.height(from)-step, s.height(to-1)+step
	field, err := trunk.NewField(ctx, series, s.Geometry, s.Box(low, high))
	if err != nil {
		return err
	}
	return s.parallel(ctx, to-from, func(i int) { s.sampleRow(field, from+i) })
}

// parallel is Planes.Each for any number of parts.
func (s *sheet) parallel(ctx context.Context, n int, work func(int)) error {
	parts := *s.Planes
	parts.Grid.NZ = n
	return parts.Each(ctx, work)
}

// perRow is how many values over the height of a row are averaged.
const perRow = 3

func (s *sheet) sampleRow(f *trunk.Field, z int) {
	ny := s.grid.NY
	columns := make([]float64, across*ny)
	for x := range across {
		dx, dy := direction(rayOf(x))
		start := s.place(x, -inwards, z)
		reach := min(ny, inwards+int(s.top[s.at(x, z)])+4)
		for y := range ny {
			v := float64(trunk.AirHu)
			if y < reach {
				v = 0
				for part := range perRow {
					off := (float64(part) - (perRow-1)/2.0) / perRow * s.grid.Size[2]
					hu, _ := f.At(Vec{start[0] + float64(y)*dx, start[1] + float64(y)*dy, start[2] + off})
					v += hu / perRow
				}
			}
			columns[y*across+x] = v
		}
	}
	// The layer runs along x, so averaging along it takes noise off and leaves
	// its thickness.
	out := s.hu[z*across*ny:]
	for y := range ny {
		line := columns[y*across : (y+1)*across]
		for x, v := range line {
			out[y*across+x] = int16((line[max(0, x-1)] + 2*v + line[min(across-1, x+1)]) / 4)
		}
	}
}

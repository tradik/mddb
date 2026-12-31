package register

import (
	"context"
	"math"

	"mddb/internal/segment"
)

// Cube is a box of cubes along the axes of the patient, in the frame of a
// reference. Its values run along x first, then y, then z.
type Cube struct {
	// Origin is the centre of the first cube.
	Origin  Vec
	Count   [3]int
	Spacing float64
}

// Outside is the value of a place the scan does not show.
const Outside = -1024

// CubeAround is the box around a mask with a margin in mm. Spacing grows when a
// side would have more than most cubes.
func CubeAround(f *Frame, mask *segment.Mask, margin, spacing float64, most int) Cube {
	bounds, _ := mask.Bounds()
	low, high := f.Bounds(bounds)
	longest := 0.0
	for a := range 3 {
		longest = max(longest, high[a]-low[a]+2*margin)
	}
	c := Cube{Spacing: max(spacing, longest/float64(most))}
	for a := range 3 {
		side := high[a] - low[a] + 2*margin
		c.Count[a] = max(1, min(most, int(math.Ceil(side/c.Spacing))))
		// The box lies evenly around the organ.
		c.Origin[a] = (low[a]+high[a])/2 - float64(c.Count[a]-1)/2*c.Spacing
	}
	return c
}

// Voxels is how many cubes the box has.
func (c *Cube) Voxels() int { return c.Count[0] * c.Count[1] * c.Count[2] }

func (c *Cube) at(x, y, z int) Vec {
	return add(c.Origin, Vec{float64(x) * c.Spacing, float64(y) * c.Spacing, float64(z) * c.Spacing})
}

// Source is the part of a series that a cube reads.
type Source struct {
	frame *Frame
	back  Rigid
	box   segment.Box
	part  *Part
}

// SourceFor is the part of a series the cube lies in after the movement back
// from the frame of the reference; empty when they have nothing in common.
func (c *Cube) SourceFor(f *Frame, fromReference Rigid) *Source {
	s := &Source{frame: f, back: fromReference}
	low, high := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for corner := range 8 {
		p := c.at((c.Count[0]-1)*(corner&1), (c.Count[1]-1)*(corner>>1&1), (c.Count[2]-1)*(corner>>2))
		slice, row, column := f.Voxel(s.back.Apply(p))
		for a, v := range [3]float64{slice, row, column} {
			low[a], high[a] = min(low[a], v), max(high[a], v)
		}
	}
	part := func(a, size int) segment.Range {
		start := min(size, max(0, int(math.Floor(low[a]))))
		return segment.Range{Start: start, End: max(start, min(size, int(math.Floor(high[a]))+2))}
	}
	s.box = segment.Box{Slices: part(0, f.Dims.Slices), Rows: part(1, f.Dims.Rows), Columns: part(2, f.Dims.Columns)}
	return s
}

// Bytes is the memory Load needs, one slice of the series included.
func (s *Source) Bytes() int64 { return PartBytes(s.frame.Dims, s.box) }

// Load reads the part.
func (s *Source) Load(ctx context.Context, reader segment.SliceReader) (err error) {
	s.part, err = LoadPart(ctx, reader, s.frame.Dims, s.box)
	return err
}

// Sample is the value at a place in the frame of the reference, between the
// voxels around it.
func (s *Source) Sample(p Vec) (value float64, ok bool) {
	slice, row, column := s.frame.Voxel(s.back.Apply(p))
	z0, dz, inZ := between(slice, s.box.Slices)
	y0, dy, inY := between(row, s.box.Rows)
	x0, dx, inX := between(column, s.box.Columns)
	if !inZ || !inY || !inX {
		return Outside, false
	}
	for corner := range 8 {
		x, y, z := corner&1, corner>>1&1, corner>>2
		weight := share(dx, x) * share(dy, y) * share(dz, z)
		if weight > 0 {
			value += weight * float64(s.part.At(z0+z, y0+y, x0+x))
		}
	}
	return value, true
}

func share(t float64, upper int) float64 {
	if upper == 1 {
		return t
	}
	return 1 - t
}

// between splits an index into the voxel below and the part of the way to the
// next. Half a voxel beyond the last one still belongs to it.
func between(at float64, r segment.Range) (whole int, way float64, ok bool) {
	if r.End <= r.Start || at < float64(r.Start)-0.5 || at > float64(r.End)-0.5 {
		return 0, 0, false
	}
	at = max(float64(r.Start), min(float64(r.End-1), at))
	whole = int(at)
	return whole, at - float64(whole), true
}

// Fill writes the values of the cube.
func (c *Cube) Fill(ctx context.Context, s *Source) ([]int16, error) {
	out := make([]int16, 0, c.Voxels())
	for z := range c.Count[2] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for y := range c.Count[1] {
			for x := range c.Count[0] {
				v, _ := s.Sample(c.at(x, y, z))
				out = append(out, int16(math.Round(v))) // #nosec G115 -- a mean of int16 values
			}
		}
	}
	return out, nil
}

// FillMask writes 1 where the mask is and 0 elsewhere.
func (c *Cube) FillMask(ctx context.Context, f *Frame, fromReference Rigid, mask *segment.Mask) ([]byte, error) {
	out := make([]byte, 0, c.Voxels())
	for z := range c.Count[2] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for y := range c.Count[1] {
			for x := range c.Count[0] {
				v, inside := f.Nearest(fromReference.Apply(c.at(x, y, z)))
				if inside && mask.At(v.Slice, v.Row, v.Column) {
					out = append(out, 1)
				} else {
					out = append(out, 0)
				}
			}
		}
	}
	return out, nil
}

package segment

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
)

const (
	tissue     = 100
	background = -50
)

// scene is a synthetic volume that records which slices are read.
type scene struct {
	dims   Dims
	value  func(v Voxel) int16
	before func(index int) error
	reads  map[int]int
}

func newScene(dims Dims, value func(Voxel) int16) *scene {
	return &scene{dims: dims, value: value, reads: map[int]int{}}
}

func (s *scene) ReadSlice(_ context.Context, index int, dst []int16) error {
	s.reads[index]++
	if s.before != nil {
		if err := s.before(index); err != nil {
			return err
		}
	}
	for i := range dst {
		dst[i] = s.value(Voxel{index, i / s.dims.Columns, i % s.dims.Columns})
	}
	return nil
}

// shape is a set of voxels given by a rule.
type shape func(v Voxel) bool

func ellipsoid(center Voxel, slices, rows, columns float64) shape {
	return func(v Voxel) bool {
		z := float64(v.Slice-center.Slice) / slices
		y := float64(v.Row-center.Row) / rows
		x := float64(v.Column-center.Column) / columns
		return z*z+y*y+x*x <= 1
	}
}

func ball(center Voxel, radius float64) shape { return ellipsoid(center, radius, radius, radius) }

func block(b Box) shape { return b.contains }

func union(shapes ...shape) shape {
	return func(v Voxel) bool {
		for _, inside := range shapes {
			if inside(v) {
				return true
			}
		}
		return false
	}
}

// paint gives the voxels of a shape one value and all others another.
func paint(inside shape) func(Voxel) int16 {
	return func(v Voxel) int16 {
		if inside(v) {
			return tissue
		}
		return background
	}
}

// each calls fn for every voxel of a volume.
func each(dims Dims, fn func(Voxel)) {
	for slice := range dims.Slices {
		for row := range dims.Rows {
			for column := range dims.Columns {
				fn(Voxel{slice, row, column})
			}
		}
	}
}

// maskOf builds a mask voxel by voxel.
func maskOf(dims Dims, inside shape) *Mask {
	m := newMask(dims)
	each(dims, func(v Voxel) {
		if inside(v) {
			if m.planes[v.Slice] == nil {
				m.planes[v.Slice] = m.newPlane()
			}
			m.set(m.planes[v.Slice], v.Row, v.Column)
		}
	})
	return m
}

func sameMask(t *testing.T, got, want *Mask) {
	t.Helper()
	if got.Count() != want.Count() {
		t.Errorf("%d voxels, want %d", got.Count(), want.Count())
	}
	each(want.dims, func(v Voxel) {
		if got.At(v.Slice, v.Row, v.Column) != want.At(v.Slice, v.Row, v.Column) {
			t.Fatalf("voxel %v: in mask %t", v, got.At(v.Slice, v.Row, v.Column))
		}
	})
}

func wantError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error %v, want %v", err, want)
	}
}

func mustGrow(t *testing.T, s *scene, opts Options) (*Mask, Report) {
	t.Helper()
	mask, report, err := Grow(t.Context(), s.dims, s, opts)
	if err != nil {
		t.Fatalf("%v, report %+v", err, report)
	}
	if mask.Count() != report.Voxels {
		t.Fatalf("report says %d voxels, the mask has %d", report.Voxels, mask.Count())
	}
	return mask, report
}

// tissueFrom selects the painted shape from the given seeds.
func tissueFrom(seeds ...Voxel) Options { return Options{Seeds: seeds, Min: 50, Max: 150} }

// component is a plain flood fill to compare with.
func component(dims Dims, inside shape, seeds ...Voxel) shape {
	found := map[Voxel]bool{}
	open := append([]Voxel(nil), seeds...)
	for len(open) > 0 {
		v := open[len(open)-1]
		open = open[:len(open)-1]
		if found[v] || !dims.box().contains(v) || !inside(v) {
			continue
		}
		found[v] = true
		open = append(open, neighbours(v)...)
	}
	return func(v Voxel) bool { return found[v] }
}

func neighbours(v Voxel) []Voxel {
	return []Voxel{
		{v.Slice - 1, v.Row, v.Column}, {v.Slice + 1, v.Row, v.Column},
		{v.Slice, v.Row - 1, v.Column}, {v.Slice, v.Row + 1, v.Column},
		{v.Slice, v.Row, v.Column - 1}, {v.Slice, v.Row, v.Column + 1},
	}
}

// noise is a random set; density is the part of voxels in it.
func noise(dims Dims, seed uint64, density float64) shape {
	random := rand.New(rand.NewPCG(seed, 1)) // #nosec G404 -- reproducible test data
	m := newMask(dims)
	for slice := range m.planes {
		m.planes[slice] = m.newPlane()
	}
	each(dims, func(v Voxel) {
		if random.Float64() < density {
			m.set(m.planes[v.Slice], v.Row, v.Column)
		}
	})
	return func(v Voxel) bool { return m.At(v.Slice, v.Row, v.Column) }
}

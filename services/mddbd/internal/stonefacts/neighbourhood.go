package stonefacts

import (
	"context"
	"math"
	"slices"

	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

const (
	// aroundMm is how much around the focus is read for the tissue beside it and
	// the noise.
	aroundMm = 25
	// growVoxels is how far beyond the focus its edge is searched.
	growVoxels = 2
)

// neighbourhood is the focus with the values around it.
type neighbourhood struct {
	*region
	field *trunk.Field
	mask  *segment.Mask
	// near are the voxels outside the focus and at most growVoxels from it.
	near []segment.Voxel
	// background is the density of the tissue around, plateau that of the dense
	// part of the focus and edge the one at its outline.
	background, plateau, edge float64
	// noise is NaN when there is no even tissue.
	noise float64
	// step is how far the threshold is moved.
	step float64
	// thickness is the resolution along the slices.
	thickness float64
}

func focusBox(g *trunk.Geometry, mask *segment.Mask, mm float64) segment.Box {
	b, _ := mask.Bounds()
	grow := func(r segment.Range, step Vec, n int) segment.Range {
		by := max(growVoxels+1, int(math.Ceil(mm/trunk.Length(step))))
		return segment.Range{Start: max(0, r.Start-by), End: min(n, r.End+by)}
	}
	return segment.Box{
		Slices: grow(b.Slices, g.Steps[0], g.Dims.Slices), Rows: grow(b.Rows, g.Steps[1], g.Dims.Rows),
		Columns: grow(b.Columns, g.Steps[2], g.Dims.Columns),
	}
}

func newNeighbourhood(ctx context.Context, s spine.Series, g *trunk.Geometry, mask *segment.Mask, fat bodycomp.Band) (*neighbourhood, error) {
	field, err := trunk.NewField(ctx, s, g, focusBox(g, mask, aroundMm))
	if err != nil {
		return nil, err
	}
	n := &neighbourhood{region: newRegion(g, voxelsOf(mask)), field: field, mask: mask, thickness: max(s.SliceThicknessMm, s.Spacing.Slice)}
	n.noise = noiseOf(field, fat)
	n.surround()
	return n, ctx.Err()
}

func (n *neighbourhood) value(v segment.Voxel) float64 {
	return float64(n.field.Part.At(v.Slice, v.Row, v.Column))
}

func (n *neighbourhood) values(voxels []segment.Voxel) []float64 {
	out := make([]float64, len(voxels))
	for i, v := range voxels {
		out[i] = n.value(v)
	}
	return out
}

func holds(b segment.Box, v segment.Voxel) bool {
	in := func(r segment.Range, i int) bool { return i >= r.Start && i < r.End }
	return in(b.Slices, v.Slice) && in(b.Rows, v.Row) && in(b.Columns, v.Column)
}

// faces are the steps to the 6 neighbours of a voxel.
var faces = [6]segment.Voxel{{Slice: -1}, {Slice: 1}, {Row: -1}, {Row: 1}, {Column: -1}, {Column: 1}}

func moved(v, by segment.Voxel) segment.Voxel {
	return segment.Voxel{Slice: v.Slice + by.Slice, Row: v.Row + by.Row, Column: v.Column + by.Column}
}

// surround finds the voxels beside the focus and the densities on both sides of
// its edge.
func (n *neighbourhood) surround() {
	seen := map[segment.Voxel]bool{}
	layer := n.voxels
	var outer []float64
	for depth := range growVoxels {
		layer = n.nextLayer(layer, seen)
		if depth == 0 {
			outer = n.values(layer)
		}
		n.near = append(n.near, layer...)
	}
	all := n.values(n.voxels)
	_, rim := n.coreAndRim(all)
	tissue := n.tissue(seen)
	slices.Sort(all)
	n.plateau = all[len(all)*9/10]
	n.edge = mean(rim)
	if len(outer) > 0 {
		n.edge = (mean(rim) + mean(outer)) / 2
	}
	n.background = n.edge
	if len(tissue) > 0 {
		slices.Sort(tissue)
		n.background = min(n.edge, tissue[len(tissue)/2])
	}
	const part = 0.1 // of the difference to the tissue around
	n.step = part * (n.plateau - n.background)
	if !math.IsNaN(n.noise) {
		n.step = max(n.step, n.noise)
	}
}

// nextLayer lists the voxels next to a layer that are neither in the focus nor seen, and
// adds them to seen.
func (n *neighbourhood) nextLayer(layer []segment.Voxel, seen map[segment.Voxel]bool) []segment.Voxel {
	var next []segment.Voxel
	for _, v := range layer {
		for _, f := range faces {
			w := moved(v, f)
			if holds(n.field.Part.Box, w) && !n.mask.At(w.Slice, w.Row, w.Column) && !seen[w] {
				seen[w] = true
				next = append(next, w)
			}
		}
	}
	return next
}

// tissue has the values beside the focus, without those at its edge.
func (n *neighbourhood) tissue(edge map[segment.Voxel]bool) []float64 {
	var out []float64
	bounds, _ := n.mask.Bounds()
	for i, hu := range n.field.Part.Values {
		if v := n.field.Part.Voxel(i); !edge[v] && !n.mask.At(v.Slice, v.Row, v.Column) && n.beside(bounds, v) {
			out = append(out, float64(hu))
		}
	}
	return out
}

// beside reports whether a voxel is close enough to belong to the tissue the
// focus lies in. b is the box around the focus.
func (n *neighbourhood) beside(b segment.Box, v segment.Voxel) bool {
	const mm = 5
	off := func(r segment.Range, i int, step Vec) float64 {
		return max(0, float64(r.Start-i), float64(i-r.End+1)) * trunk.Length(step)
	}
	steps := n.geometry.Steps
	away := max(off(b.Slices, v.Slice, steps[0]), off(b.Rows, v.Row, steps[1]), off(b.Columns, v.Column, steps[2]))
	return away <= max(mm, (growVoxels+1)*n.geometry.Largest())
}

// enclosed reports whether all neighbours of a voxel belong to the focus.
func (n *neighbourhood) enclosed(v segment.Voxel) bool {
	for _, f := range faces {
		if w := moved(v, f); !n.mask.At(w.Slice, w.Row, w.Column) {
			return false
		}
	}
	return true
}

// at is the focus as it is with another threshold: the voxels above it that are
// connected with its densest one, none farther than growVoxels outside.
func (n *neighbourhood) at(threshold float64) *region {
	open := map[segment.Voxel]bool{}
	top := n.voxels[0]
	for _, v := range n.voxels {
		open[v] = n.value(v) >= threshold
		if n.value(v) > n.value(top) {
			top = v
		}
	}
	for _, v := range n.near {
		open[v] = n.value(v) >= threshold
	}
	open[top] = false
	found := []segment.Voxel{top}
	for next := 0; next < len(found); next++ {
		for _, f := range faces {
			if w := moved(found[next], f); open[w] {
				open[w] = false
				found = append(found, w)
			}
		}
	}
	slices.SortFunc(found, compareVoxels)
	return newRegion(n.geometry, found)
}

func compareVoxels(a, b segment.Voxel) int {
	return slices.Compare([]int{a.Slice, a.Row, a.Column}, []int{b.Slice, b.Row, b.Column})
}

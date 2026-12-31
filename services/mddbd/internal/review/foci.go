package review

import (
	"cmp"
	"context"
	"math"
	"slices"

	"mddb/internal/cells"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

// DenseFocus is a connected group of voxels far above soft tissue in or at a
// kidney or a gallbladder.
type DenseFocus struct {
	Focus

	// Voxels are those above the middle between the values of the structure and
	// of the dense part of the focus, where its border is. Size, volume and
	// CoreHU are measured on them, MeanHU on all voxels above the threshold.
	Voxels    int
	VolumeMm3 float64
	// SizeMm is the extent along the columns, rows and slices.
	SizeMm        [3]float64
	MaxDiameterMm float64
	MaxHU, MeanHU float64
	CoreHU        float64
	// Measured describes the values of these voxels, Errors how exact all of
	// this is.
	Measured Measured
	Errors   FocusErrors
	Band     string
	Position Position
	Suggestion

	// core are the voxels, as numbers in the part.
	core []int32
}

// Position is where in the structure a focus lies.
type Position struct {
	// Region is one of the Region constants.
	Region string
	// Third is upper, middle or lower, along the axis to the head.
	Third string
	// toHollow is the distance from the hollow in mm; 0 when there is none.
	toHollow float64
}

// The regions.
const (
	RegionCollectingSystem = "collectingSystem"
	RegionHilum            = "hilum"
	RegionParenchyma       = "parenchyma"
	RegionUndetermined     = "undetermined"
	RegionLumen            = "lumen"
)

// Foci are the dense foci of a structure.
type Foci struct {
	// ThresholdHU is what counted as dense: the value asked for, or more when
	// the noise of the scan reaches that high.
	ThresholdHU float64
	// Contrast says why dense voxels cannot be read as foci; the list is empty
	// then.
	Contrast string
	List     []DenseFocus
}

// The reasons of Foci.Contrast.
const (
	ContrastEnhanced = "the structure is as dense as after contrast agent, which hides a calcification or looks like one"
	ContrastFilled   = "dense material fills most of the hollow of the kidney: contrast agent and a large stone cannot be told apart"
)

const (
	// hilumMm is how far beyond a kidney its vessels and the ureter are searched.
	hilumMm = 12
	// wallMm is how far beyond any structure a focus may reach.
	wallMm = 2.5
	// nearMm is the distance of a focus from the hollow at which it counts as
	// in it: one cell of 2 mm between them.
	nearMm = 4.5
	// mouthMm is the depth up to which the hollow of a kidney is its hilum.
	mouthMm = 6
	// hollowMl is the least volume of a hollow.
	hollowMl = 0.4
	// fatHU is below what the tissue of a kidney has.
	fatHU = -10
	// enhancedHU is above what a kidney or bile has without contrast agent.
	enhancedHU = 60
	// filledMl is the volume above which dense material may fill the hollow.
	filledMl = 2
	// noiseSDs is how far above the median noise does not reach.
	noiseSDs = 5.5
	// calyxMm is how far from the hollow the ends of the calyces reach into the
	// tissue, with urine in them that a scan does not tell from tissue.
	calyxMm = 10
)

// surroundings are the parts of a structure a focus can lie in.
type surroundings struct {
	// area is where a focus may lie.
	area []bool
	// toHollow is the squared distance from the hollow, depth that from the
	// outside.
	toHollow, depth []float32
	hasHollow       bool
	// filled is the part of the hollow that is dense.
	filled   float64
	filledMl float64
}

// DenseFoci looks for groups of least voxels or more above minHU. The structure
// is a kidney or a gallbladder.
func (s *Structure) DenseFoci(ctx context.Context, minHU float64, least int) (Foci, error) {
	f := Foci{ThresholdHU: max(minHU, math.Ceil(s.Density.Median+noiseSDs*s.Density.RobustSD))}
	if s.Density.Median >= enhancedHU {
		f.Contrast, f.ThresholdHU = ContrastEnhanced, minHU
		return f, nil
	}
	dense := make([]bool, len(s.part.Values))
	perCell := make([]int32, s.grid.Count())
	for i, v := range s.part.Values {
		if dense[i] = float64(v) >= f.ThresholdHU; dense[i] {
			perCell[s.cell(i)]++
		}
	}
	around, err := s.surroundings(ctx, perCell)
	if err != nil {
		return f, err
	}
	if s.kind == Kidney && around.filledMl >= filledMl && around.filled >= 0.5 {
		f.Contrast = ContrastFilled
		return f, nil
	}
	voxels := s.voxelGrid()
	for i, in := range dense {
		if !in || !around.area[s.cell(i)] {
			continue
		}
		group := voxels.Component(dense, i)
		if len(group) >= least && s.belongs(group, around) {
			f.List = append(f.List, s.denseFocus(group, around, f.ThresholdHU))
		}
	}
	slices.SortFunc(f.List, func(a, b DenseFocus) int {
		return cmp.Or(cmp.Compare(b.VolumeMm3, a.VolumeMm3), slices.Compare(a.CentreMm[:], b.CentreMm[:]))
	})
	return f, ctx.Err()
}

func (s *Structure) voxelGrid() cells.Grid {
	slice, row, column := s.frame.Spacing()
	b := s.part.Box
	return cells.Grid{
		NX: b.Columns.End - b.Columns.Start, NY: b.Rows.End - b.Rows.Start, NZ: b.Slices.End - b.Slices.Start,
		Size: [3]float64{column, row, slice},
	}
}

// surroundings finds the hollow of a kidney: the fat, vessels and collecting
// system that its tissue lies around.
func (s *Structure) surroundings(ctx context.Context, dense []int32) (*surroundings, error) {
	a := &surroundings{depth: s.grid.Distances(s.solid, true), area: s.grid.Near(s.solid, wallMm)}
	if s.kind != Kidney {
		return a, ctx.Err()
	}
	means, err := s.cellMeans(ctx)
	if err != nil {
		return nil, err
	}
	perCell := s.factor[0] * s.factor[1] * s.factor[2]
	hollow := make([]bool, len(s.solid))
	var denseCells, hollowCells float64
	for i, in := range s.solid {
		isDense := in && 2*int(dense[i]) >= perCell
		if isDense {
			denseCells++
		}
		hollow[i] = in && !isDense && (!s.inside[i] || means[i] < fatHU && a.depth[i] > rimMm*rimMm)
	}
	parts := s.grid.Components(hollow, int(math.Ceil(hollowMl*1000/s.grid.CellVolume())))
	for _, part := range parts {
		hollowCells += float64(len(part))
		for _, i := range part {
			hollow[i] = true
		}
	}
	a.filledMl, a.filled = denseCells*s.grid.CellVolume()/1000, denseCells/max(1, denseCells+hollowCells)
	if a.hasHollow = len(parts) > 0; a.hasHollow {
		a.toHollow = s.grid.Distances(hollow, false)
		for i, d := range a.toHollow {
			a.area[i] = a.area[i] || d <= hilumMm*hilumMm
		}
	}
	return a, ctx.Err()
}

// belongs tells a focus of the structure from a rib or a piece of bowel that
// reaches into its surroundings.
func (s *Structure) belongs(group []int32, a *surroundings) bool {
	in := 0
	for _, i := range group {
		if a.area[s.cell(int(i))] {
			in++
		}
	}
	return 10*in >= 9*len(group)
}

// denseFocus measures a group of voxels, which are dense from the limit on.
func (s *Structure) denseFocus(group []int32, a *surroundings, limit float64) DenseFocus {
	f := DenseFocus{MaxHU: math.Inf(-1)}
	var all stats.Histogram
	for _, i := range group {
		v := float64(s.part.Values[i])
		all.Add(s.part.Values[i])
		f.MeanHU += v / float64(len(group))
		f.MaxHU = max(f.MaxHU, v)
	}
	top := all.Quantile(0.9)
	middle := (top + s.Density.Median) / 2
	core := s.above(group, middle)
	f.core, f.Voxels = core, len(core)
	f.CoreHU = stats.Rounded(s.mean(core), 0)
	f.MeanHU = stats.Rounded(f.MeanHU, 0)
	f.Focus = s.focus(core)
	voxels := s.voxelGrid()
	f.VolumeMm3 = stats.Rounded(float64(len(core))*voxels.CellVolume(), 1)
	for axis, r := range [3]segment.Range{f.Bounds.Columns, f.Bounds.Rows, f.Bounds.Slices} {
		f.SizeMm[axis] = stats.Rounded(float64(r.End-r.Start)*voxels.Size[axis], 1)
	}
	diameter, _ := longest(&voxels, core)
	f.MaxDiameterMm = stats.Rounded(diameter, 1)
	f.Measured = s.measured(core, limit)
	f.Errors = s.focusErrors(&f, group, top, middle)
	f.Band = band(f.CoreHU)
	f.Position = s.position(core, a)
	f.Suggestion = s.suggest(&f)
	return f
}

// Mask marks the voxels of a focus of this structure.
func (s *Structure) Mask(f *DenseFocus) (*segment.Mask, error) {
	mask, err := segment.NewMask(s.frame.Dims)
	if err != nil {
		return nil, err
	}
	for _, i := range f.core {
		v := s.part.Voxel(int(i))
		mask.Add(v.Slice, segment.Run{Row: v.Row, Start: v.Column, End: v.Column + 1})
	}
	return mask, nil
}

// longest is the largest extent of a set of voxels over directions about 15
// degrees apart, the size of a voxel in that direction, along, included.
func longest(g *cells.Grid, set []int32) (most, along float64) {
	const steps = 12
	for turn := range steps {
		for tilt := range steps {
			a, b := math.Pi*float64(turn)/steps, math.Pi*float64(tilt)/steps
			d := [3]float64{math.Cos(a) * math.Sin(b), math.Sin(a) * math.Sin(b), math.Cos(b)}
			low, high := math.Inf(1), math.Inf(-1)
			for _, i := range set {
				x, y, z := g.Place(int(i))
				at := float64(x)*g.Size[0]*d[0] + float64(y)*g.Size[1]*d[1] + float64(z)*g.Size[2]*d[2]
				low, high = min(low, at), max(high, at)
			}
			voxel := math.Hypot(math.Hypot(d[0]*g.Size[0], d[1]*g.Size[1]), d[2]*g.Size[2])
			if extent := high - low + voxel; extent > most {
				most, along = extent, voxel
			}
		}
	}
	return most, along
}

// position tells where a focus lies.
func (s *Structure) position(core []int32, a *surroundings) Position {
	p := Position{Region: RegionLumen, Third: s.third(core)}
	if s.kind != Kidney {
		return p
	}
	if p.Region = RegionUndetermined; !a.hasHollow {
		return p
	}
	// The voxel of the focus that is next to the hollow, and the one deepest in
	// the kidney.
	nearest, depth := math.Inf(1), 0.0
	for _, i := range core {
		cell := s.cell(int(i))
		nearest = min(nearest, math.Sqrt(float64(a.toHollow[cell])))
		depth = max(depth, math.Sqrt(float64(a.depth[cell])))
	}
	p.toHollow = nearest
	switch {
	case nearest <= nearMm && depth > mouthMm:
		p.Region = RegionCollectingSystem
	case depth == 0 || nearest <= nearMm:
		p.Region = RegionHilum
	default:
		p.Region = RegionParenchyma
	}
	return p
}

// third is the part of the structure, from its lower to its upper end, a set of
// voxels lies in.
func (s *Structure) third(set []int32) string {
	height := func(slice, row, column float64) float64 { return s.frame.Place(slice, row, column)[2] }
	bounds, _ := s.mask.Bounds()
	low, high := s.frame.Bounds(bounds)
	at := 0.0
	for _, i := range set {
		v := s.part.Voxel(int(i))
		at += height(float64(v.Slice), float64(v.Row), float64(v.Column)) / float64(len(set))
	}
	switch part := (at - low[2]) / (high[2] - low[2]); {
	case part < 1.0/3:
		return "lower"
	case part < 2.0/3:
		return "middle"
	}
	return "upper"
}

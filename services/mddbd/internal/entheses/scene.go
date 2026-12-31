package entheses

import (
	"context"
	"math"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
	"mddb/internal/wall"
)

const (
	// cellMm is the usual side of the cells.
	cellMm = 1.0
	// What is read of a side, from the femoral head: to the outside, to the front
	// and to the back, down and up, and beyond the middle, where the right side looks for
	// foci on both sides of the symphysis.
	outMm, frontMm, backMm, downMm, upMm, acrossMm = 95, 80, 100, 80, 190, 30
	// denseAbove is by how much more than soft tissue a cell is dense at least, and
	// noises how many times the noise of the scan.
	denseAbove, noises = 130, 10
	// denseWithContrast is the least value with contrast agent, above most vessels.
	denseWithContrast = 350
	// boneMl is the least volume of a part that is bone.
	boneMl = 3
	// brightShare is the part of a bone that is as dense as a focus at least. Vessels
	// filled with contrast agent are as large, and less dense.
	brightShare = 0.1
	// marrowMm closes the spaces in bone.
	marrowMm = 3
	// bytesPerCell is what the steps take for every cell.
	bytesPerCell = 40
	gasHu        = -300
)

// scene is one side of the pelvis.
type scene struct {
	*closeup.View
	opts Options
	// side is 0 for the right one, and out leads from the middle to it: -1 or 1.
	side int
	// mm is the side of the cells.
	mm      float64
	out     float64
	head    Vec
	pelvis  *wall.Pelvis
	vessels []Vessel
	// soft, noise and denseHu are values of the scan. outlineHu is from when on a cell
	// belongs to a bone: with contrast agent less than denseHu, at which the thin
	// outline of a bone falls into pieces.
	soft, noise, denseHu, outlineHu float64
	// bone are the cells of the large dense parts, and awayBone their distance
	// squared.
	bone     []bool
	awayBone []float32
	// filled is bone with its marrow.
	filled []bool
	// small are the other dense parts.
	small [][]int32
}

// corners enclose what is read of a side.
func corners(p *wall.Pelvis, side int) (low, high Vec) {
	h := p.Heads[side]
	low, high = Vec{h[0] - outMm, h[1] - frontMm, h[2] - downMm}, Vec{p.Middle + acrossMm, h[1] + backMm, h[2] + upMm}
	if side == 1 {
		low[0], high[0] = p.Middle-acrossMm, h[0]+outMm
	}
	return low, high
}

// newScene reads a side and splits what is dense into bone and small parts.
func newScene(ctx context.Context, in *Input, g *trunk.Geometry, p *wall.Pelvis, side int, opts Options) (*scene, error) {
	low, high := corners(p, side)
	view, err := closeup.New(ctx, in.Series, g, low, high, opts.cellMm)
	if err != nil {
		return nil, err
	}
	s := &scene{View: view, opts: opts, side: side, mm: opts.cellMm, out: float64(2*side - 1), head: p.Heads[side], pelvis: p, vessels: in.Vessels, soft: p.MuscleHu}
	s.noise = s.NoiseHu(s.soft-60, s.soft+60)
	s.outlineHu = s.soft + max(denseAbove, noises*s.noise)
	s.denseHu = opts.DenseHu
	if s.denseHu == 0 {
		s.denseHu = s.outlineHu
		if in.ContrastAgent == nil || *in.ContrastAgent {
			s.denseHu = max(s.denseHu, denseWithContrast)
		}
	}
	s.outlineHu = min(s.outlineHu, s.denseHu)
	s.split()
	return s, ctx.Err()
}

// above marks the cells from a density on.
func (s *scene) above(least float64) []bool {
	out := make([]bool, len(s.Hu))
	for i, hu := range s.Hu {
		out[i] = float64(hu) >= least
	}
	return out
}

// isBone reports whether a part from outlineHu on is a bone, by its size and by how
// much of it is as dense as calcium.
func (s *scene) isBone(part []int32) bool {
	if float64(len(part))*s.Grid.CellVolume() < boneMl*1000 {
		return false
	}
	bright := 0
	for _, i := range part {
		if float64(s.Hu[i]) >= s.denseHu {
			bright++
		}
	}
	return float64(bright) >= brightShare*float64(len(part))
}

func (s *scene) split() {
	s.bone = make([]bool, len(s.Hu))
	for _, part := range closeup.Parts(&s.Grid, s.above(s.outlineHu)) {
		if s.isBone(part) {
			for _, i := range part {
				s.bone[i] = true
			}
		}
	}
	dense := s.above(s.denseHu)
	for i, in := range s.bone {
		dense[i] = dense[i] && !in
	}
	s.small = closeup.Parts(&s.Grid, dense)
	s.awayBone = s.Grid.Distances(s.bone, false)
	s.filled = s.Grid.Close(s.bone, marrowMm)
	s.Grid.FillSlices(s.filled)
}

// from is where a place lies against the femoral head: outwards, to the back and
// upwards.
func (s *scene) from(p Vec) (out, back, up float64) {
	return (p[0] - s.head[0]) * s.out, p[1] - s.head[1], p[2] - s.head[2]
}

// aside is how far a place lies from the middle of the body, on this side.
func (s *scene) aside(p Vec) float64 { return (p[0] - s.pelvis.Middle) * s.out }

func (s *scene) sideName() string {
	if s.side == 0 {
		return SideRight
	}
	return SideLeft
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

package bowel

import (
	"math"

	"mddb/internal/bodycomp/measured"
)

// What the sources of error stand for.
const (
	basisVoxel       = "voxel size"
	basisThreshold   = "gas threshold moved by 100 HU"
	basisSlice       = "distance of the slices"
	basisOblique     = "obliquity of the cross-section"
	basisContent     = "border of stool or fluid beside the wall"
	basisBorder      = "border of the region moved by half a cell"
	basisNoise       = "noise of the scan"
	basisAccuracy    = "evenness of the densities over the scan"
	basisBlur        = "blur of the scan"
	basisSpread      = "spread between the sections"
	basisBloom       = "blur of dense content"
	basisSmallLevels = "levels close to the least size"
	basisRepeat      = "outpouchings that touch or are smaller than the scan resolves"
)

const (
	// leastTilt is the angle in radians by which a direction may always be wrong.
	leastTilt = 0.09
	// contentPart is how much wider the lumen can be, as a part of the calibre, for
	// the part of it that is no gas.
	contentPart = 0.25
)

// calibreValue is the calibre of a section with its error.
func (c *scene) calibreValue(s *section) Value {
	tilt := max(leastTilt, min(math.Pi/4, s.tilt))
	content := contentPart * (1 - s.gasShare) * s.calibre
	return measured.New(s.calibre, 1,
		measured.Source{Basis: basisThreshold, Minus: s.minus, Plus: s.plus},
		measured.Even(basisVoxel, max(c.voxelMm, c.grid.Size[0])/2),
		measured.Even(basisSlice, c.sliceMm/2),
		measured.Source{Basis: basisOblique, Minus: s.calibre * (1 - math.Sqrt(math.Cos(tilt)))},
		measured.Even(basisContent, content),
	).NotBelow(0)
}

// regionMl is the volume of a region whose border may lie half a cell further in
// or out.
func (c *scene) regionMl(cells []int32) Value {
	if len(cells) == 0 {
		return measured.New(0, 2, measured.Source{Basis: basisBorder, Plus: c.ml(1)})
	}
	p := c.patchOf(cells, 1)
	border := 0
	for i, in := range p.set {
		if !in {
			continue
		}
		p.grid.Neighbours(i, func(j int) {
			if !p.set[j] {
				border++
			}
		})
	}
	// A face of a cell is about 1.5 times the surface it stands for.
	return measured.New(c.ml(len(cells)), 2, measured.Even(basisBorder, c.ml(border)/2/1.5)).NotBelow(0)
}

// sizeValue is a length between two borders.
func (c *scene) sizeValue(mm float64) Value {
	return measured.New(mm, 1, measured.Even(basisVoxel, max(c.voxelMm, c.grid.Size[0])), measured.Even(basisSlice, c.sliceMm/2)).NotBelow(0)
}

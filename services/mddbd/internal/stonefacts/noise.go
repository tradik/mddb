package stonefacts

import (
	"math"
	"slices"

	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/trunk"
)

// blockSide is the side of a block in voxels in which the noise is measured, and
// enoughBlocks the least number of blocks.
const blockSide, enoughBlocks = 5, 20

func mean(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}

// spread is the standard deviation.
func spread(v []float64) float64 {
	m, sum := mean(v), 0.0
	for _, x := range v {
		sum += (x - m) * (x - m)
	}
	return math.Sqrt(sum / float64(len(v)))
}

// readBlock fills in the values of the block that starts at a voxel.
func readBlock(f *trunk.Field, block []float64, slice, row, column int) {
	for i := range block {
		block[i] = float64(f.Part.At(slice, row+i/blockSide, column+i%blockSide))
	}
}

// noiseOf is the spread of the values in even tissue: of all blocks of voxels
// whose mean is that of fat or soft tissue, a quarter has a smaller spread. NaN
// when there are too few.
func noiseOf(f *trunk.Field, fat bodycomp.Band) float64 {
	b := f.Part.Box
	var all []float64
	block := make([]float64, blockSide*blockSide)
	for slice := b.Slices.Start; slice < b.Slices.End; slice++ {
		for row := b.Rows.Start; row+blockSide <= b.Rows.End; row += blockSide {
			for column := b.Columns.Start; column+blockSide <= b.Columns.End; column += blockSide {
				readBlock(f, block, slice, row, column)
				if m := mean(block); fat.Holds(m) || bodycomp.DefaultMuscleHu.Holds(m) {
					all = append(all, spread(block))
				}
			}
		}
	}
	if len(all) < enoughBlocks {
		return math.NaN()
	}
	slices.Sort(all)
	return all[len(all)/4]
}

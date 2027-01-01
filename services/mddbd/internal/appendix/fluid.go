package appendix

import (
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
)

const (
	// fluidMm is how far from the tube fluid is looked for.
	fluidMm = 30
	// leastDeepMm is half the least thickness of a pocket. A border of soft tissue
	// and fat has the density of fluid, too, and is thinner.
	leastDeepMm = 2.5
	// leastFluidMl is the least volume of a pocket.
	leastFluidMl = 0.5
	// borderMm is how far a pocket reaches beyond the cells whose neighbours are all
	// fluid.
	borderMm = 1.5
	// wallShare is the part of the edge with soft tissue behind it from which a
	// pocket lies in a wall.
	wallShare = 0.5
)

const (
	statementNoFluid = "No pocket of fluid without a wall was seen within 30 mm. Thin layers of fluid are not found, and fluid between loops looks like fluid in bowel."
	statementFluid   = "Fluid without a visible wall lies within 30 mm. It can also be a loop with a wall too thin to be seen, or a part of the bladder."
	statementFluidNo = "Fluid was not looked for, because no structure was found to look around."
)

// smooth is the mean of a cell and those around it.
func (s *scene) smooth(i int) float64 {
	sum, n := float64(s.Hu[i]), 1.0
	closeup.Around(&s.Grid, i, func(j int, _ float64) { sum, n = sum+float64(s.Hu[j]), n+1 })
	return sum / n
}

// fluidCells are the cells close to the tube with the value of fluid, without thin
// borders.
func (s *scene) fluidCells(away []float32) []bool {
	set := make([]bool, len(away))
	for i, d := range away {
		if d > 1 && d <= fluidMm*fluidMm && s.Hu[i] > -100 && s.Hu[i] < 100 {
			mean := s.smooth(i)
			set[i] = mean >= fluidLow && mean <= fluidHigh
		}
	}
	return trunk.Open(&s.Grid, set, leastDeepMm)
}

// edgeOf counts the faces at the edge of a pocket. all are those behind which a cell
// was looked at, and soft those with soft tissue there.
func (s *scene) edgeOf(part []int32, inside []bool) (edge, soft, all int) {
	for _, i := range part {
		s.Grid.Neighbours(int(i), func(j int) {
			if inside[j] {
				return
			}
			edge++
			// What lies two cells further out is behind the blur of the border.
			far := 3*(j-int(i)) + int(i)
			if far < 0 || far >= len(s.Hu) {
				return
			}
			all++
			if s.Hu[far] > fluidHigh || s.Hu[j] > fluidHigh+10 {
				soft++
			}
		})
	}
	return edge, soft, all
}

// pocket measures a pocket of fluid with a number of faces at its edge.
func (s *scene) pocket(part []int32, inside []bool, edge int, away []float32) FluidPocket {
	g := &s.Grid
	p := FluidPocket{DistanceMm: math.Inf(1)}
	centre, sum := Vec{}, 0.0
	for _, i := range part {
		centre = trunk.Along(centre, s.Place(int(i)), 1/float64(len(part)))
		sum += float64(s.Hu[i]) / float64(len(part))
		p.DistanceMm = min(p.DistanceMm, math.Sqrt(float64(away[i])))
	}
	ml := g.CellVolume() / 1000
	p.Centre, p.DistanceMm = s.Where(centre), measured.Rounded(p.DistanceMm, 0)
	// A face of a cell is about 1.5 times the surface it stands for.
	size := len(part) // and the border, where the mean of the neighbours is no longer that of fluid
	for i, near := range g.Near(inside, borderMm) {
		if near && !inside[i] && float64(s.Hu[i]) >= s.middle {
			size++
		}
	}
	p.VolumeMl = measured.New(float64(size)*ml, 1, measured.Even(basisBorder, float64(edge)*ml/1.5/2*max(1, s.SliceMm))).NotBelow(0)
	p.MeanHu = measured.New(sum, 0, measured.Even(basisNoise, 2*s.noise/math.Sqrt(float64(len(part))/8)), measured.Even(basisAccuracy, closeup.AccuracyHu))
	return p
}

// freeFluid looks for fluid close to the tube.
func (s *scene) freeFluid(away []float32) FreeFluid {
	out := FreeFluid{Assessed: true, Pockets: []FluidPocket{}, Statement: statementNoFluid}
	g := &s.Grid
	for _, part := range g.Components(s.fluidCells(away), int(leastFluidMl*1000/g.CellVolume())) {
		inside := g.SetOf(part)
		edge, soft, all := s.edgeOf(part, inside)
		if float64(soft) >= wallShare*float64(max(1, all)) {
			out.InLoops++
			continue
		}
		out.Pockets = append(out.Pockets, s.pocket(part, inside, edge, away))
		out.Statement = statementFluid
	}
	return out
}

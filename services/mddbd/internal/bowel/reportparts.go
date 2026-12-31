package bowel

import (
	"math"

	"mddb/internal/bodycomp/measured"
)

func (a *analysis) reportLevels() {
	b := a.out
	b.Levels = []Level{}
	for i := range a.levels {
		s := &a.levels[i]
		id := int(a.owner[s.above])
		l := Level{
			Centre: locate(a.Geometry, s.centre), WidthMm: a.sizeValue(s.width), Quadrant: a.quadrant(s.centre), Segment: id, Class: ClassUndetermined,
			AreaCm2: measured.New(s.areaMm2/100, 1, measured.Even(basisVoxel, math.Pi*s.width*a.grid.Size[0]/2/100)).NotBelow(0),
			FluidMl: a.regionMl(s.fluid),
		}
		// The lower border of the fluid is often a guess.
		l.FluidMl = measured.New(l.FluidMl.Value, 1, append(l.FluidMl.Uncertainty.Sources, measured.Even(basisContent, contentPart*l.FluidMl.Value))...).NotBelow(0)
		if id > 0 {
			l.Class = b.Segments[id-1].Class
		}
		b.Levels = append(b.Levels, l)
	}
}

func (a *analysis) pocketOf(p *pocket) GasPocket {
	return GasPocket{
		Location: p.location, Quadrant: a.quadrant(p.shape.centre), VolumeMl: a.regionMl(p.cells), LongMm: round1(p.shape.long), ThickMm: round1(max(0, p.shape.deep)),
		Centre: locate(a.Geometry, p.shape.centre), Box: boxOf(a.Geometry, p.shape.low, p.shape.high), Reason: p.reason,
	}
}

func (a *analysis) reportGas() {
	b := a.out
	b.GasOutsideBowel, b.GasUnclear = []GasPocket{}, []GasPocket{}
	for i := range a.loose {
		b.GasOutsideBowel = append(b.GasOutsideBowel, a.pocketOf(&a.loose[i]))
		b.cells.loose = append(b.cells.loose, a.loose[i].cells...)
	}
	b.GasOutsideBowelMl = a.regionMl(b.cells.loose)
	for i := range a.unclear {
		p := a.pocketOf(&a.unclear[i])
		p.Reason = "No wall shows around this gas. It has the round form of a loop, whose wall can be too thin to be seen, so it is not listed as gas outside bowel."
		b.GasUnclear = append(b.GasUnclear, p)
	}
}

// pouchSize is the largest extent. Dense content looks larger than it is.
func (a *analysis) pouchSize(p *pouch) Value {
	v := a.sizeValue(p.shape.long)
	if p.dense {
		bloom := measured.Source{Basis: basisBloom, Minus: 2 * max(a.voxelMm, a.grid.Size[0])}
		v = measured.New(p.shape.long, 1, append(v.Uncertainty.Sources, bloom)...).NotBelow(0)
	}
	return v
}

func (a *analysis) reportPouches() {
	b := a.out
	b.Outpouchings, b.PouchesByArea = []Outpouching{}, []PouchesCount{}
	counts := map[string]int{}
	for i := range a.pouches {
		p := &a.pouches[i]
		q := a.quadrant(p.shape.centre)
		counts[q]++
		b.Segments[p.segment].Outpouchings++
		b.cells.pouches = append(b.cells.pouches, p.cells...)
		b.Outpouchings = append(b.Outpouchings, Outpouching{
			Segment: p.segment + 1, Quadrant: q, SizeMm: a.pouchSize(p), VolumeMl: a.regionMl(p.cells), DenseContent: p.dense,
			Centre: locate(a.Geometry, p.shape.centre), Box: boxOf(a.Geometry, p.shape.low, p.shape.high),
		})
	}
	for _, q := range []string{QuadrantUpperLeft, QuadrantUpperRight, QuadrantLowerLeft, QuadrantLowerRight} {
		b.PouchesByArea = append(b.PouchesByArea, PouchesCount{q, countValue(counts[q])})
	}
}

// countValue is a number of outpouchings with its error: two that touch count as
// one, and small ones are missed.
func countValue(n int) Value {
	return measured.New(float64(n), 0, measured.Even(basisRepeat, max(1, math.Sqrt(float64(n))))).NotBelow(0)
}

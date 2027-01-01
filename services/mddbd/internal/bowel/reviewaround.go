package bowel

import (
	"fmt"
	"math"
	"mddb/internal/bodycomp/measured"
)

// thickestRun finds the run of sections with the largest median thickness of the
// wall, of at least some mm. at is the middle of the run, -1 without any.
func (t *traced) thickestRun(least float64) (at int, mm float64, kept []float64) {
	at, mm = -1, least
	for from := range t.wall {
		var all []float64
		for k := from; k < min(len(t.wall), from+wallRun); k++ {
			if t.wall[k] != nil {
				all = append(all, *t.wall[k])
			}
		}
		if len(all) < wallRun {
			continue
		}
		if usual := median(append([]float64(nil), all...)); usual >= mm {
			at, mm, kept = from+wallRun/2, usual, all
		}
	}
	return at, mm, kept
}

func (a *analysis) reviewWall() {
	for i, t := range a.traced {
		if !compared(t.class) {
			continue
		}
		best, most, kept := t.thickestRun(a.opts.WallThicknessMm)
		if best < 0 {
			continue
		}
		value := a.wallValue(kept)
		l := t.liningAround(best, wallReach)
		a.suggest(PlaceToReview{
			Kind: KindWall, Segment: i + 1, Class: t.class, Centre: locate(a.Geometry, t.sections[best].centre), Box: a.stretch(t, best-2, best+2),
			Measurements: map[string]Value{MeasureWall: value},
			ComparedWith: Mark{MeasureWall, a.opts.WallThicknessMm, "mm", "distended segment, " + basisCommon},
			Reasons:      []string{fmt.Sprintf("Between gas inside and fat outside the wall is %.1f mm thick over at least %.0f mm. A loop or a muscle that lies against it looks the same.", most, wallRun*sectionMm)},
			Checks: []Check{
				{"beyondMeasurementError", value.Uncertainty.Low >= a.opts.WallThicknessMm}, {"fatAllAround", float64(l.judged) >= 0.6*float64(l.edge)},
				{"wellDistended", t.sections[best].calibre >= 1.25*distendedMm}, {"mostlyGas", t.sections[best].gasShare >= gasFilled}, {"thinSlices", a.sliceMm <= thinSliceMm},
			},
		})
	}
}

func (a *analysis) reviewFat() {
	if a.out.Fat.ReferenceHu == nil {
		return
	}
	for i, t := range a.traced {
		k, around, ok := densest(a.around[i])
		rise := around.usual() - a.elsewhere.usual()
		if !ok || !compared(t.class) || rise < a.opts.FatDensityRiseHu {
			continue
		}
		value := measured.New(rise, 0, measured.Even(basisNoise, 2*math.Hypot(around.noise(), a.elsewhere.noise())), measured.Even(basisAccuracy, densityAccuracyHu))
		a.suggest(PlaceToReview{
			Kind: KindFat, Segment: i + 1, Class: t.class, Centre: locate(a.Geometry, t.sections[k].centre), Box: a.stretch(t, k-fatRun/2, k+fatRun/2),
			Measurements: map[string]Value{MeasureFatRise: value, MeasureFat: a.fatValue(around), MeasureFatElsewhere: *a.out.Fat.ReferenceHu},
			ComparedWith: Mark{MeasureFatRise, a.opts.FatDensityRiseHu, "HU", "fat of the same person far from bowel, " + basisCommon},
			Reasons:      []string{fmt.Sprintf("The fat around the segment is %.0f HU denser than elsewhere in the abdomen.", rise)},
			Checks: []Check{
				{"beyondMeasurementError", value.Uncertainty.Low >= a.opts.FatDensityRiseHu}, {"muchFatAround", len(around) >= 4*leastFatCells},
				{"muchFatElsewhere", len(a.elsewhere) >= 20*leastFatCells}, {"noMetal", a.metalShare == 0}, {"thinSlices", a.sliceMm <= thinSliceMm},
			},
		})
	}
}

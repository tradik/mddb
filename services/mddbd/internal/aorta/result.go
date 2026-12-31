package aorta

import "fmt"

// result puts the answer together.
func (a *analysis) result() *Aorta {
	v := a.vessel
	a.zones = a.findZones()
	out := &Aorta{
		Contrast: v.contrast, SliceMm: rounded(max(a.series.Spacing.Slice, a.series.SliceThicknessMm), 2),
		SoftTissueHu: v.soft, NoiseHu: rounded(a.tube.noise, 0), Options: a.opts,
		ZonesCertain: a.zones.basis == BasisVertebrae, ZoneBasis: a.zones.basis,
		Stations: a.stations(), Mask: a.tube.mask, CalciumMask: a.tube.calcium,
	}
	lumen := make([]float64, len(out.Stations))
	for i := range out.Stations {
		lumen[i] = out.Stations[i].LumenHu
	}
	out.LumenHu = median(lumen)
	out.Calcium.ThresholdHu = rounded(a.tube.threshold, 0)
	var calcium amount
	var area float64
	for i := range v.sections {
		calcium = calcium.plus(a.tube.amounts[i])
		area += v.sections[i].shape.area / 4 / float64(len(v.sections))
	}
	out.LumenUncertainty = a.meanError(area)
	out.Calcium.VolumeMm3, out.Calcium.VolumeUncertainty = rounded(calcium.volume, 0), calcium.uncertainty()
	out.Calcium.Score, out.Calcium.NoScoreReason = a.tube.scoreOf(a.series, v.contrast)
	if out.Calcium.Score != nil {
		u := Uncertainty{Basis: []Term{}}
		if calcium.volume > 0 { // the score grows with the volume
			u = *out.Calcium.VolumeUncertainty.Times(*out.Calcium.Score/calcium.volume, 0)
		}
		out.Calcium.ScoreUncertainty = &u
	}
	if a.split != nil {
		out.Bifurcation = a.bifurcation()
	}
	out.Summary = a.summaryOf(v, a.zones.arch, out.Stations)
	out.PlacesToReview = a.review(out)
	out.Confidence = confidenceOf(v)
	out.Warnings = a.warnings(out)
	return out
}

func (a *analysis) bifurcation() *Bifurcation {
	iliac := func(s *section) *Iliac {
		if s == nil {
			return nil
		}
		return &Iliac{Centre: a.both(s.origin), Diameters: diametersOf(s)}
	}
	return &Bifurcation{
		Centre: a.both(a.split.origin), DistanceMm: rounded(a.vessel.distance(a.split.origin), 1), Certain: a.split.certain,
		Uncertainty: uncertain(1, Term{Source: SourceEnds, PlusMinus: a.split.within}, Term{Source: SourceVoxel, PlusMinus: a.survey.cell[2]}),
		LeftIliac:   iliac(a.split.iliacs[0]), RightIliac: iliac(a.split.iliacs[1]),
	}
}

// confidenceOf is the part of the wall that shows, over the whole length.
func confidenceOf(v *vessel) float64 {
	var sum float64
	for i := range v.sections {
		sum += v.sections[i].clear()
	}
	return rounded(sum/float64(len(v.sections)), 2)
}

const (
	thickWarning = 2.5 // mm
	noiseWarning = 40  // HU
	// goesOn is how much of the scan in mm lies beyond an end of the line when
	// the vessel is said to be lost there.
	goesOn = 25
)

func (a *analysis) warnings(out *Aorta) []string {
	list := []string{}
	add := func(format string, args ...any) { list = append(list, fmt.Sprintf(format, args...)) }
	if !out.Contrast {
		add("The scan holds no contrast agent. The outer wall is measured where fat, lung or bone lies beside it, and layers and channels inside the vessel do not show.")
	}
	if !out.ZonesCertain {
		add("The zones are estimated, not taken from named vertebrae.")
	}
	if worst := out.SliceMm; worst > thickWarning {
		add("The slices are %.1f mm apart or thick: diameters are less precise where the vessel runs at a slant, and small calcium and thin lines may not show.", worst)
	}
	if a.tube.noise > noiseWarning {
		add("The images are noisy, which makes the edge of the vessel less precise.")
	}
	if missing := out.Summary.LengthMm - out.Summary.ClearMm; missing >= stationMm {
		add("The edge of the vessel is not clear along %.0f mm. Diameters there are estimates and are not marked.", missing)
	}
	metal := 0
	for i := range out.Stations {
		if out.Stations[i].Metal {
			metal++
		}
	}
	if metal > 0 {
		add("There is metal in or beside the vessel at %d stations. Their values may be wrong.", metal)
	}
	first, last := a.vessel.sections[0].origin, a.vessel.sections[len(a.vessel.sections)-1].origin
	if a.highest(a.series.Dims)-first[2] > goesOn && a.zones.arch == 0 {
		add("The vessel is not followed up to the upper end of the scan. The part above is missing here.")
	}
	switch {
	case a.split == nil && last[2]-a.survey.origin[2] > goesOn:
		add("The vessel is not followed down to the lower end of the scan, and no bifurcation is found. The part below is missing here.")
	case a.split != nil && !a.split.certain:
		add("The bifurcation is taken from where the diameter falls, because the two iliac arteries do not show apart.")
	}
	return list
}

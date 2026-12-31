package main

import (
	"maps"
	"math"
	"slices"

	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// The errors in the answer of a review.

// dicomFocusErrors are those of a dense focus; sizeMm along the columns, rows
// and slices.
type dicomFocusErrors struct {
	SizeMm        [3]*stats.Uncertainty `json:"sizeMm"`
	MaxDiameterMm *stats.Uncertainty    `json:"maxDiameterMm"`
	VolumeMm3     *stats.Uncertainty    `json:"volumeMm3"`
	CoreHu        *stats.Uncertainty    `json:"coreHu"`
}

// dicomMeasuredPart describes the voxels of a part of a structure.
type dicomMeasuredPart struct {
	Density stats.Density `json:"density"`
	// Deviation sets their mean against the whole structure and against the
	// tissue next to them.
	Deviation stats.Deviation `json:"deviation"`
}

func newDicomMeasuredPart(m *review.Measured) dicomMeasuredPart {
	return dicomMeasuredPart{m.Density, m.Deviation}
}

// dicomNoise is that of a scan, measured in the structure.
type dicomNoise struct {
	SdHu float64 `json:"sdHu"`
	// Blocks is how many blocks of about 8 mm it is the median of.
	Blocks int `json:"blocks"`
}

// setErrors sets the values of a change against their errors.
func (c *dicomReviewChange) setErrors(before, after *dicomMaskInfo) {
	a, b := before.Errors, after.Errors
	c.Uncertainty = dicomErrors{"meanDifferenceHu": stats.Difference(1, a.meanHu, b.meanHu, stats.Term{Source: stats.SourceCalibration, PlusMinus: stats.CalibrationHU})}
	changes := map[string]float64{"meanDifferenceHu": c.MeanDifferenceHu}
	if c.VolumeDifferenceMl != nil {
		c.Uncertainty["volumeDifferenceMl"] = stats.Difference(2, a.volumeMm3.Times(1e-3, 3), b.volumeMm3.Times(1e-3, 3))
		if p := percentChange(*before.VolumeMm3, *after.VolumeMm3, a.volumeMm3, b.volumeMm3); p != nil {
			c.Uncertainty["volumePercent"] = p.Uncertainty
		}
		changes["volumeDifferenceMl"], changes["volumePercent"] = *c.VolumeDifferenceMl, *c.VolumePercent
	}
	c.Uncertainty.known()
	c.Beyond = c.Uncertainty.beyond(changes)
	for _, name := range slices.Sorted(maps.Keys(c.Beyond)) {
		if !c.Beyond[name] {
			c.Within = append(c.Within, name)
		}
	}
	if a.meanHu == nil || b.meanHu == nil {
		c.Limits = append(c.Limits, dicomLimitNoError)
	}
}

// dicomFocusChange is that of a focus since it was last seen.
type dicomFocusChange struct {
	FromDate                string      `json:"fromDate"`
	MaxDiameterDifferenceMm float64     `json:"maxDiameterDifferenceMm"`
	VolumeDifferenceMm3     float64     `json:"volumeDifferenceMm3"`
	CoreDifferenceHu        float64     `json:"coreDifferenceHu"`
	Uncertainty             dicomErrors `json:"uncertainty"`
	Beyond                  dicomBeyond `json:"beyondMeasurementError"`
}

func newDicomFocusChange(fromDate string, before, after *review.DenseFocus) *dicomFocusChange {
	a, b := &before.Errors, &after.Errors
	c := &dicomFocusChange{
		FromDate: fromDate, MaxDiameterDifferenceMm: roundTo(after.MaxDiameterMm-before.MaxDiameterMm, 1),
		VolumeDifferenceMm3: roundTo(after.VolumeMm3-before.VolumeMm3, 1), CoreDifferenceHu: after.CoreHU - before.CoreHU,
		Uncertainty: dicomErrors{
			"maxDiameterDifferenceMm": stats.Difference(1, a.MaxDiameterMm, b.MaxDiameterMm),
			"volumeDifferenceMm3":     stats.Difference(1, a.VolumeMm3, b.VolumeMm3),
			"coreDifferenceHu": stats.Difference(0, widest(a.CoreHU), widest(b.CoreHU),
				stats.Term{Source: stats.SourceCalibration, PlusMinus: stats.CalibrationHU}),
		},
	}
	c.Beyond = c.Uncertainty.beyond(map[string]float64{
		"maxDiameterDifferenceMm": c.MaxDiameterDifferenceMm, "volumeDifferenceMm3": c.VolumeDifferenceMm3, "coreDifferenceHu": c.CoreDifferenceHu,
	})
	return c
}

// widest takes the longer side of an interval that is longer on one side: the
// blur of two scans is not the same.
func widest(u *stats.Uncertainty) *stats.Uncertainty {
	if u.Bias == "" {
		return u
	}
	middle := u.Interval.Low + u.PlusMinus
	return stats.Combine(0, stats.Term{Source: stats.SourceVoxel, PlusMinus: math.Max(u.Interval.High-middle, u.PlusMinus)})
}

// displacementError is that of the distance between places of two dates: what is
// left between the outlines, and half a voxel in each scan.
func displacementError(a, b *register.Frame, registration float64) *stats.Uncertainty {
	half := func(f *register.Frame) float64 {
		slice, row, column := f.Spacing()
		return max(slice, row, column) / 2
	}
	return stats.Combine(1, stats.Term{Source: stats.SourceRegistration, PlusMinus: registration},
		stats.Term{Source: stats.SourceVoxel, PlusMinus: math.Hypot(half(a), half(b))})
}

package spine

import (
	"fmt"
	"math"
)

// The values of Review.Measurement.
const (
	MeasureBodyHeight   = "bodyHeight"
	MeasureWedge        = "wedgeRatio"
	MeasureBiconcavity  = "biconcavityRatio"
	MeasureTrabecular   = "trabecularHu"
	MeasureCanal        = "canalMm"
	MeasureUpperRim     = "upperRimMm"
	MeasureLowerRim     = "lowerRimMm"
	MeasureDiscHeight   = "discHeight"
	MeasureGas          = "discGasMl"
	MeasureCalcium      = "discCalciumMl"
	MeasureSagittal     = "sagittalOffsetMm"
	MeasureCoronal      = "coronalOffsetMm"
	MeasureEndplateLost = "endplateUnclear"
)

// The values of Review.Kind.
const (
	KindVertebra  = "vertebra"
	KindDisc      = "disc"
	KindAlignment = "alignment"
)

// review lists the measurements beyond the thresholds, from the head to the feet.
func (a *analysis) review(s *Spine) []Review {
	out := []Review{}
	density := byLevel(s, func(v *Vertebra) float64 { return orNaN(v.TrabecularHu) })
	canal := byLevel(s, func(v *Vertebra) float64 { return orNaN(v.CanalMm) })
	bodies, discs := byLevel(s, func(v *Vertebra) float64 { return v.Heights.mean() }), discHeights(s)
	nextBody, nextDisc := 0, 0
	for i := range a.levels.discs {
		if nextDisc < len(s.Discs) && s.Discs[nextDisc].UpperLevel == i {
			out = append(out, reviewDisc(s, nextDisc, expected(discs, i))...)
			nextDisc++
		} else {
			out = append(out, a.lostDisc(i))
		}
		if nextBody < len(s.Vertebrae) && s.Vertebrae[nextBody].Level == i+1 {
			if v := &s.Vertebrae[nextBody]; !v.Metal {
				out = append(out, reviewBody(v, s.Options, expected(bodies, i), expected(density, i), expected(canal, i))...)
			}
			nextBody++
		}
	}
	return out
}

func reviewBody(v *Vertebra, o Options, height, density, canal float64) []Review {
	var out []Review
	add := func(measurement, unit string, value float64, comparison *float64, threshold float64, reason string) {
		out = append(out, Review{
			Kind: KindVertebra, Level: v.Level, Label: v.Label, Measurement: measurement, Unit: unit,
			Value: value, Comparison: comparison, Threshold: threshold, Reason: reason, Centre: v.Centre, Box: v.Box,
		})
	}
	h := v.Heights
	if mean := h.mean(); mean < o.MinBodyHeightRatio*height {
		add(MeasureBodyHeight, "mm", rounded(mean, 1), pointer(height, 1), o.MinBodyHeightRatio,
			"The mean height of the vertebral body is low against the adjacent ones.")
	}
	if v.WedgeRatio < o.MinBodyHeightRatio {
		add(MeasureWedge, "ratio", v.WedgeRatio, nil, o.MinBodyHeightRatio,
			"The vertebral body is lower in front than at the back.")
	}
	if v.BiconcavityRatio < o.MinBodyHeightRatio {
		add(MeasureBiconcavity, "ratio", v.BiconcavityRatio, nil, o.MinBodyHeightRatio,
			"The vertebral body is lower in the middle than at its edges.")
	}
	if hu := orNaN(v.TrabecularHu); hu < o.MinDensityRatio*density && density-hu > o.MinDensityDropHu {
		add(MeasureTrabecular, "HU", hu, pointer(density, 0), o.MinDensityRatio,
			"The density inside the vertebral body is low against the adjacent ones.")
	}
	if mm := orNaN(v.CanalMm); mm < o.MinCanalRatio*canal {
		add(MeasureCanal, "mm", mm, pointer(canal, 1), o.MinCanalRatio,
			"The spinal canal is less deep from front to back than at the adjacent levels.")
	}
	for _, r := range []struct {
		measurement, reason string
		rim                 Rim
	}{
		{MeasureUpperRim, "Bone reaches beyond the expected outline at the upper endplate.", v.UpperRim},
		{MeasureLowerRim, "Bone reaches beyond the expected outline at the lower endplate.", v.LowerRim},
	} {
		if r.rim.ExtentMm > o.MaxRimMm && r.rim.VolumeMl > o.MinRimMl {
			add(r.measurement, "mm", r.rim.ExtentMm, nil, o.MaxRimMm, r.reason)
			out[len(out)-1].Centre = *r.rim.Tip
		}
	}
	return out
}

func pointer(v float64, digits int) *float64 {
	v = rounded(v, digits)
	return &v
}

// alignment is that below a level, nil without one.
func (s *Spine) alignment(upperLevel int) *Alignment {
	for i := range s.Alignments {
		if s.Alignments[i].UpperLevel == upperLevel {
			return &s.Alignments[i]
		}
	}
	return nil
}

func reviewDisc(s *Spine, i int, height float64) []Review {
	var out []Review
	d, o := &s.Discs[i], s.Options
	add := func(kind, measurement, unit string, value float64, comparison *float64, threshold float64, reason string) {
		out = append(out, Review{
			Kind: kind, Level: d.UpperLevel, Label: d.Label, Measurement: measurement, Unit: unit,
			Value: value, Comparison: comparison, Threshold: threshold, Reason: reason, Centre: d.Centre, Box: d.Box,
		})
	}
	if mean := d.Heights.mean(); mean < o.MinDiscHeightRatio*height {
		add(KindDisc, MeasureDiscHeight, "mm", rounded(mean, 1), pointer(height, 1), o.MinDiscHeightRatio,
			"The mean height of the disc space is low against the adjacent ones.")
	}
	if d.GasMl >= o.MinGasMl {
		add(KindDisc, MeasureGas, "ml", d.GasMl, nil, o.MinGasMl, "There are voxels with the density of gas in the disc space.")
	}
	if ml := orNaN(d.CalciumMl); ml >= o.MinCalciumMl {
		add(KindDisc, MeasureCalcium, "ml", ml, nil, o.MinCalciumMl, "There are voxels with the density of calcium or bone in the disc space.")
	}
	a := s.alignment(d.UpperLevel)
	if a == nil {
		return out
	}
	if math.Abs(a.SagittalMm) > o.MaxOffsetMm {
		add(KindAlignment, MeasureSagittal, "mm", a.SagittalMm, nil, o.MaxOffsetMm, "The upper vertebral body is displaced to the front or back against the lower one.")
	}
	if math.Abs(a.CoronalMm) > o.MaxOffsetMm {
		add(KindAlignment, MeasureCoronal, "mm", a.CoronalMm, nil, o.MaxOffsetMm, "The upper vertebral body is displaced to the side against the lower one.")
	}
	return out
}

// lostDisc marks a boundary whose endplates are not found although the levels
// beside it are.
func (a *analysis) lostDisc(i int) Review {
	d := a.levels.discs[i]
	reach := newBounds()
	for _, side := range [4]int{back, right, front, left} {
		u, v := direction(side)
		reach.add(a.voxel(d.frame.place(u*d.width/2, v*d.depth/2, plateReach)))
		reach.add(a.voxel(d.frame.place(u*d.width/2, v*d.depth/2, -plateReach)))
	}
	return Review{
		Kind: KindDisc, Level: i, Label: a.names.disc(i), Measurement: MeasureEndplateLost, Unit: "ratio",
		Value: rounded(min(d.above.found, d.below.found), 2), Threshold: minFound,
		Reason: fmt.Sprintf("The endplates beside the disc space show on less than %.0f %% of their surface, so it is not measured.", 100*minFound),
		Centre: a.at(d.frame.origin), Box: boxOf(reach.box(a.series.Dims)),
	}
}

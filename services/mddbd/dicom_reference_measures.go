package main

import (
	"context"
	"math"
	"slices"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/locate"
	"mddb/internal/reference"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/stats"
)

// Which measurements are held against reference values, and where: only one taken
// at the place the studies measured.

// dicomOrganPlaces are the organs with reference values for their volume.
var dicomOrganPlaces = map[string]string{
	string(locate.Liver): reference.Liver, string(locate.Spleen): reference.Spleen,
	string(locate.LeftKidney): reference.Kidney, string(locate.RightKidney): reference.Kidney,
}

// organReferences are the volume of an organ the scan holds as a whole.
func organReferences(organ string, mask *dicomMaskInfo) []reference.Measurement {
	place := dicomOrganPlaces[organ]
	if place == "" || mask.VolumeMm3 == nil || mask.Incomplete {
		return nil
	}
	value := referenceValue(roundTo(*mask.VolumeMm3/1000, 2), mask.Errors.volumeMm3.Times(1e-3, 2))
	return []reference.Measurement{{Name: reference.VolumeMl, Place: place, Value: value}}
}

// references are the densities of the tissue of a liver.
func (v *dicomLiverValues) references() []reference.Measurement {
	// The error of the mean covers what differs within the scan. Set against people
	// scanned elsewhere, the calibration of the scanner counts too.
	mean := v.Uncertainty["meanHu"]
	if mean != nil {
		mean = stats.Combine(1, append(slices.Clone(mean.Basis), stats.Term{Source: stats.SourceCalibration, PlusMinus: stats.CalibrationHU})...)
	}
	out := []reference.Measurement{{Name: reference.MeanHu, Place: reference.Liver, Value: referenceValue(v.MeanHu, mean)}}
	if v.LiverMinusSpleenHu != nil {
		out = append(out, reference.Measurement{
			Name: reference.LiverMinusSpleenHu, Place: reference.Liver, Value: referenceValue(*v.LiverMinusSpleenHu, v.Uncertainty["liverMinusSpleenHu"]),
		})
	}
	return out
}

// scanFacts are those the density of the liver was judged by.
func (v *dicomLiverValues) scanFacts() dicomScanFacts {
	return dicomScanFacts{statedYes(v.Contrast), v.Kvp}
}

// bodyReferences are the areas at the third lumbar vertebra.
func bodyReferences(b *bodycomp.Body) (out []reference.Measurement) {
	at := &b.Reference
	if at.Level != reference.LevelL3 || !at.LevelCertain {
		return nil
	}
	for _, m := range []struct {
		name  string
		value *measured.Value
	}{
		{reference.MuscleCm2, &at.Slab.MuscleCm2}, {reference.MuscleHu, at.Slab.MuscleHu},
		{reference.SubcutaneousFatCm2, &at.Slab.SubcutaneousFatCm2}, {reference.VisceralFatCm2, &at.Slab.VisceralFatCm2},
	} {
		if m.value != nil {
			out = append(out, reference.Measurement{Name: m.name, Place: reference.LevelL3, Value: *m.value})
		}
	}
	return out
}

const (
	// The studies measured just above the bifurcation, where the vessel is still
	// round; the nearest cross-section that is not part of the division is 5 mm up.
	dicomAboveBifurcationMm = 5
	dicomStationWithinMm    = 2.5 // half the distance of two stations
)

// aortaReferences are the diameters at the places of the studies the aorta itself
// shows: those above its bifurcation. The others lie at the pulmonary artery, the
// coeliac trunk and the renal arteries, which the module does not find.
func aortaReferences(a *aorta.Aorta) (out []reference.Measurement) {
	if a.Bifurcation == nil || !a.Bifurcation.Certain {
		return nil
	}
	for _, at := range []struct {
		place   string
		aboveMm float64
	}{{reference.AortaAboveBifurcation5cm, 50}, {reference.AortaAtBifurcation, dicomAboveBifurcationMm}} {
		var nearest *aorta.Station
		off := math.Inf(1)
		for i := range a.Stations {
			if d := math.Abs(a.Stations[i].DistanceMm - (a.Bifurcation.DistanceMm - at.aboveMm)); d < off {
				nearest, off = &a.Stations[i], d
			}
		}
		if nearest == nil || off > dicomStationWithinMm || !nearest.BoundaryClear || nearest.Metal {
			continue
		}
		out = append(out, reference.Measurement{
			Name: reference.EquivalentMm, Place: at.place, Value: referenceValue(nearest.EquivalentMm, &nearest.DiameterUncertainty),
		})
	}
	return out
}

// spineReferences are the density inside the first lumbar vertebra and the heights
// of the disc spaces, of levels whose names are certain and that have no metal
// near. noise is that of a density, see spineNoise.
//
// The spine is measured without an error. A height lies between two endplates, and
// each may be half a step of the scan along the column off; a density has the
// calibration of the scanner and the noise.
func spineReferences(sp *spine.Spine, noise *float64) (out []reference.Measurement) {
	if !sp.LabelsCertain {
		return nil
	}
	metal := map[int]bool{}
	for i := range sp.Vertebrae {
		metal[sp.Vertebrae[i].Level] = sp.Vertebrae[i].Metal
	}
	if v := firstLumbar(sp); v != nil && noise != nil {
		u := stats.Combine(1, stats.Term{Source: stats.SourceCalibration, PlusMinus: stats.CalibrationHU}, stats.Term{Source: stats.SourceNoise, PlusMinus: *noise})
		out = append(out, reference.Measurement{Name: reference.TrabecularHu, Place: v.Label, Value: referenceValue(*v.TrabecularHu, u)})
	}
	half := stats.Term{Source: stats.SourceVoxel, PlusMinus: math.Sqrt2 * sp.SliceMm / 2}
	for i := range sp.Discs {
		d := &sp.Discs[i]
		if metal[d.UpperLevel] || metal[d.LowerLevel] {
			continue
		}
		for _, h := range []struct {
			name  string
			value float64
		}{{reference.AnteriorMm, d.Heights.AnteriorMm}, {reference.MiddleMm, d.Heights.MiddleMm}, {reference.PosteriorMm, d.Heights.PosteriorMm}} {
			out = append(out, reference.Measurement{Name: h.name, Place: d.Label, Value: referenceValue(h.value, stats.Combine(1, half)).NotBelow(0)})
		}
	}
	return out
}

// firstLumbar is the first lumbar vertebra when its density can be used.
func firstLumbar(sp *spine.Spine) *spine.Vertebra {
	for i := range sp.Vertebrae {
		if v := &sp.Vertebrae[i]; sp.LabelsCertain && v.Label == "L1" && !v.Metal && v.TrabecularHu != nil {
			return v
		}
	}
	return nil
}

const (
	// dicomNoiseReachMm is how far from the middle of a vertebra its noise is taken,
	// inside the spongy part of any adult.
	dicomNoiseReachMm = 5
	// dicomNoiseParts: values within 5 mm of each other are not independent, so the
	// cube of 10 mm counts as eight values.
	dicomNoiseParts = 8
)

// spineNoise is the part of the noise that stays in the mean density of the first
// lumbar vertebra, nil when that has no density to use. The spread of spongy bone
// is in it, so that it is rather too large. Like every noise of the module it is twice
// the standard error.
func (s *Server) spineNoise(ctx context.Context, collection, key string, sp *spine.Spine) (noise *float64, err error) {
	v := firstLumbar(sp)
	if v == nil {
		return nil, nil
	}
	err = s.readDicomSeries(ctx, collection, key, func(d *dicomSeries) error {
		spacing := dicomMaskSpacing(d.manifest)
		if spacing == nil {
			return nil
		}
		dims := dicomDims(d.manifest)
		around := func(at, step float64, count int) segment.Range {
			return segment.Range{Start: max(0, int(math.Ceil(at-dicomNoiseReachMm/step))), End: min(count, int(math.Floor(at+dicomNoiseReachMm/step))+1)}
		}
		at := v.Centre.Voxel
		part, err := loadDicomPart(ctx, d, segment.Box{
			Slices: around(at.Slice, spacing.Slice, dims.Slices), Rows: around(at.Row, spacing.Row, dims.Rows), Columns: around(at.Column, spacing.Column, dims.Columns),
		})
		if err != nil {
			return err
		}
		noise = new(roundTo(2*spreadOf(part.Values)/math.Sqrt(dicomNoiseParts), 1))
		return nil
	})
	return noise, err
}

func spreadOf(values []int16) float64 {
	var sum, squares float64
	for _, v := range values {
		sum, squares = sum+float64(v), squares+float64(v)*float64(v)
	}
	n := float64(len(values))
	return math.Sqrt(max(0, squares/n-sum*sum/(n*n)))
}

// analysisMeasurements are the measurements of an analysis that have reference
// values. contrast is what the analysis saw of contrast agent, nil when it does not
// tell.
func (s *Server) analysisMeasurements(ctx context.Context, collection, key string, result any) (list []reference.Measurement, contrast *bool, err error) {
	switch r := result.(type) {
	case *spine.Spine:
		noise, err := s.spineNoise(ctx, collection, key, r)
		return spineReferences(r, noise), nil, err
	case *aorta.Aorta:
		return aortaReferences(r), &r.Contrast, nil
	case *bodycomp.Body:
		return bodyReferences(r), nil, nil
	}
	return nil, nil, nil
}

// analysisReferences holds the result of an analysis against the table.
func (s *Server) analysisReferences(ctx context.Context, of *dicomAnalysisTarget, c dicomReferenceChoice, series dicomMeta, result any) ([]reference.Assessment, error) {
	refs, err := s.referencesOf(ctx, of.Collection, of.Key, c)
	if err != nil || refs == nil {
		return nil, err
	}
	list, contrast, err := s.analysisMeasurements(ctx, of.Collection, of.Key, result)
	scan := newDicomScanFacts(series)
	if contrast != nil {
		scan.contrast = contrast
	}
	return refs.of(scan, list), err
}

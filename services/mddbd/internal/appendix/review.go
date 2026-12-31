package appendix

import (
	"fmt"
	"math"
)

// review lists what a clinician may want to look at.
func (out *Appendix) review() {
	suggest := func(p PlaceToReview) {
		p.Confidence = round2(p.Confidence)
		out.PlacesToReview = append(out.PlacesToReview, p)
	}
	for i := range out.DenseContent {
		d := &out.DenseContent[i]
		if d.Kind != KindAppendicolith {
			continue
		}
		suggest(PlaceToReview{
			Kind: KindAppendicolith, Centre: d.Centre, Reasons: d.Reasons, Confidence: d.Confidence,
			Measurements: map[string]Value{MeasureLongest: d.DiametersMm[0], MeasureVolume: d.VolumeMm3, MeasureMeanHu: d.MeanHu, MeasureMaxHu: d.MaxHu},
		})
	}
	if v, mark := out.LargestDiameterMm, out.Options.ReviewDiameterMm; v != nil && mark > 0 && v.Value >= mark {
		where := "The limit lies within the measurement error."
		share := 0.6
		if v.Uncertainty.Low >= mark {
			where, share = "That is beyond the measurement error.", 1
		}
		suggest(PlaceToReview{
			Kind: KindDiameter, Centre: *out.LargestAt, Measurements: map[string]Value{MeasureDiameter: *v}, Confidence: share * out.Confidence,
			Reasons: []string{fmt.Sprintf("The outer diameter reaches %.1f mm; the limit you set is %.1f mm. %s", v.Value, mark, where)},
		})
	}
	if out.Fat.Raised != nil && *out.Fat.Raised {
		suggest(PlaceToReview{
			Kind: KindFat, Centre: out.middle(), Measurements: map[string]Value{MeasureDifference: *out.Fat.DifferenceHu}, Confidence: 0.8 * out.Confidence,
			Reasons: []string{fmt.Sprintf("The fat around the tube is %.0f HU denser than the fat far from bowel in the same scan, more than the measurement error. Small vessels in it do the same.", out.Fat.DifferenceHu.Value)},
		})
	}
	for i := range out.FreeFluid.Pockets {
		p := &out.FreeFluid.Pockets[i]
		suggest(PlaceToReview{
			Kind: KindFluid, Centre: p.Centre, Measurements: map[string]Value{MeasureFluid: p.VolumeMl, MeasureMeanHu: p.MeanHu}, Confidence: 0.6 * out.Confidence,
			Reasons: []string{fmt.Sprintf("A pocket as dense as fluid, without a visible wall, lies %.0f mm from the tube.", math.Round(p.DistanceMm))},
		})
	}
}

// middle is the station halfway along the tube.
func (out *Appendix) middle() Place { return out.Centreline[len(out.Centreline)/2].Place }

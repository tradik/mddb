package main

import (
	"context"

	"mddb/internal/appendix"
	"mddb/internal/closeup"
	"mddb/internal/entheses"
)

// Results of the appendix and of the attachments of tendons in which every field has
// a value.

func denseFocus(more float64) closeup.Focus {
	return closeup.Focus{
		Centre: placeAt(40), DiametersMm: [3]appendix.Value{bowelValue(5+more, 0.5), bowelValue(4, 0.5), bowelValue(3, 0.5)},
		VolumeMm3: bowelValue(31+10*more, 4), MeanHu: bowelValue(450, 20), MaxHu: bowelValue(700, 20), EdgeHu: 240,
	}
}

// fullAppendix is wider at the later date.
func fullAppendix(later bool) *appendix.Appendix {
	more := 0.0
	if later {
		more = 6
	}
	check := []appendix.Check{{Name: "a", Passed: true}, {Name: "b"}}
	mark := func(kind, measure string, value float64) appendix.PlaceToReview {
		return appendix.PlaceToReview{
			Kind: kind, Centre: placeAt(40), Measurements: map[string]appendix.Value{measure: bowelValue(value, 0.5)}, Reasons: []string{"it is dense", "it is compact"}, Confidence: 0.6,
		}
	}
	dense, position := denseFocus(0), appendix.Position{Name: new(appendix.PositionPelvic)}
	if !later {
		position = appendix.Position{Reason: "it turns"}
	}
	return &appendix.Appendix{
		Status: appendix.StatusFound, Statement: "A tube at the caecum was followed.", Reasons: []appendix.Reason{{Code: appendix.ReasonLittleFat, Text: "There is little fat."}},
		Confidence: 0.5, Checks: check, OtherCandidates: 1,
		PlacesToReview: []appendix.PlaceToReview{mark(appendix.KindAppendicolith, appendix.MeasureLongest, 5), mark(appendix.KindDiameter, appendix.MeasureDiameter, 7+more)},
		Caecum:         &appendix.Caecum{Lowest: placeAt(50), Basis: "largeBowelLike", ContentMl: 80, FatShare: 0.5},
		Base:           new(placeAt(50)), Tip: new(placeAt(20)), LengthMm: new(bowelValue(70, 5)), LargestDiameterMm: new(bowelValue(7+more, 0.5)), LargestAt: new(placeAt(30)),
		Wall: appendix.Wall{ThicknessMm: new(bowelValue(2, 0.5)), MeasuredShare: 0.5}, Content: appendix.Content{GasShare: 0.5, SoftShare: 0.5},
		DenseContent: []appendix.DenseContent{{Focus: dense, Kind: appendix.KindAppendicolith, AlongMm: 12, Confidence: 0.8, Reasons: []string{"it is dense"}}},
		Fat:          appendix.Fat{AroundHu: new(bowelValue(-80, 4)), ReferenceHu: new(bowelValue(-105, 3)), DifferenceHu: new(bowelValue(25, 5)), Raised: new(true)},
		FreeFluid:    appendix.FreeFluid{Assessed: true, Pockets: []appendix.FluidPocket{{Centre: placeAt(30), VolumeMl: bowelValue(2, 1), MeanHu: bowelValue(8, 3), DistanceMm: 4}}, Statement: "One pocket of fluid lies near it."},
		Position:     position, Centreline: []appendix.Station{{Place: placeAt(50), Content: appendix.ContentGas}},
		Assessed: []string{"its course"}, NotAssessed: []string{"inflammation"}, Warnings: []string{"There is little fat.", "a warning"}, Limits: []string{"The appendix is not called healthy."},
		SliceMm: 1, InPlaneMm: 0.7, ContrastAgent: new(true), Options: appendix.Options{Factor: 1},
	}
}

// fullEntheses has a larger focus at the later date, and another one is gone.
func fullEntheses(later bool) *entheses.Entheses {
	more := 0.0
	if later {
		more = 6
	}
	focus := func(kind, site, side string, at entheses.Vec) entheses.Focus {
		return entheses.Focus{
			Focus: denseFocus(more), Kind: kind, Site: site, Side: side, SiteDistanceMm: 4, DistanceToBoneMm: bowelValue(3, 1), GapHu: new(40.0), SeparateConfidence: 0.8,
			Confidence: 0.7, Reasons: []string{"it is dense"}, FromHeadMm: at,
		}
	}
	trochanter, crest, vein := entheses.SiteGreaterTrochanter, entheses.SiteIliacCrest, entheses.SiteSymphysis
	foci := []entheses.Focus{
		focus(entheses.KindCalcification, trochanter, entheses.SideRight, entheses.Vec{-60, 10, -10}),
		focus(entheses.KindPhlebolith, vein, entheses.SideMiddle, entheses.Vec{40, 40, -30}),
	}
	if !later {
		foci = append(foci, focus(entheses.KindAtBone, crest, entheses.SideLeft, entheses.Vec{0, 0, 120}), focus(entheses.KindCalcification, entheses.SiteIschium, entheses.SideLeft, entheses.Vec{0, 40, -50}))
	}
	mark := func(f *entheses.Focus) entheses.PlaceToReview {
		return entheses.PlaceToReview{
			Kind: f.Kind, Site: f.Site, Side: f.Side, Centre: f.Centre, Reasons: f.Reasons, Confidence: f.Confidence, Measurements: map[string]entheses.Value{entheses.MeasureLongest: f.DiametersMm[0]},
		}
	}
	muscle := func(area float64) entheses.Muscle {
		return entheses.Muscle{Centre: new(placeAt(60)), AreaCm2: new(bowelValue(area, 1)), MeanHu: new(bowelValue(50, 2))}
	}
	difference := func(v float64) *entheses.Difference {
		return &entheses.Difference{Value: bowelValue(v, 1), Percent: 10, BeyondMeasurementError: true}
	}
	return &entheses.Entheses{
		Status: entheses.StatusPartly, Statement: "Only a part of the attachment sites was searched for calcium.", Reasons: []entheses.Reason{{Code: "scanTooCoarse", Text: "The slices are thick."}},
		PlacesToReview: []entheses.PlaceToReview{mark(&foci[0])}, Foci: foci,
		Sites: []entheses.Site{
			{Name: trochanter, Side: entheses.SideRight, Assessed: true, Place: new(placeAt(40)), Foci: 1}, {Name: crest, Side: entheses.SideLeft, Assessed: true},
			{Name: entheses.SiteIschium, Side: entheses.SideLeft, Assessed: !later, Reason: "the scan does not show the whole site"}, {Name: vein, Side: entheses.SideMiddle, Assessed: true},
		},
		Iliopsoas: entheses.Iliopsoas{Level: "between the femoral heads and the iliac spines", AboveHeadsMm: 60, Right: muscle(14 + more), Left: muscle(15), AreaDifference: difference(3), DensityDifference: difference(5)},
		Heads:     []entheses.Place{placeAt(0), placeAt(0)}, ThresholdHu: 180, NotAssessed: []string{"tears and inflammation of tendons"}, Assessed: []string{"dense foci"},
		Warnings: []string{"a warning"}, Limits: []string{"A list without foci does not mean that the tendons are healthy."}, SliceMm: 1, InPlaneMm: 0.7, ContrastAgent: new(false), Options: entheses.Options{Factor: 1},
	}
}

// fullTissue lets the two analyses answer with these, as fullResults does.
func fullTissue(columns int) (undo func()) {
	appendixBefore, enthesesBefore := analyseAppendix, analyseEntheses
	analyseAppendix = func(_ context.Context, in appendix.Input, _ appendix.Options) (*appendix.Appendix, error) {
		return fullAppendix(in.Series.Dims.Columns > columns), nil
	}
	analyseEntheses = func(_ context.Context, in entheses.Input, _ entheses.Options) (*entheses.Entheses, error) {
		e := fullEntheses(in.Series.Dims.Columns > columns)
		if in.Series.Dims.Columns <= columns {
			e.Iliopsoas.Left = entheses.Muscle{Reason: "the muscle cannot be told from what touches it"}
		}
		return e, nil
	}
	return func() { analyseAppendix, analyseEntheses = appendixBefore, enthesesBefore }
}

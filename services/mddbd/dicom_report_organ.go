package main

import (
	"mddb/internal/locate"
	"mddb/internal/stats"
)

// The part of a report about organs.

func (l *dicomMeasures) addShape(s *dicomShape) {
	l.addExtent(s.ExtentMm, [3]*stats.Uncertainty{s.Uncertainty["extentMm"], s.Uncertainty["extentMm"], s.Uncertainty["extentMm"]})
	if s.SurfaceMm2 > 0 {
		l.add("surfaceMm2", &s.SurfaceMm2, s.Uncertainty["surfaceMm2"])
		l.add("sphericity", &s.Sphericity, s.Uncertainty["sphericity"])
	}
}

func (l *dicomMeasures) addExtent(mm [3]float64, u [3]*stats.Uncertainty) {
	for i, name := range []string{"extentColumnsMm", "extentRowsMm", "extentSlicesMm"} {
		l.add(name, &mm[i], u[i])
	}
}

func (l *dicomMeasures) addLiver(v *dicomLiverValues) {
	l.add("liverTissueMeanHu", &v.MeanHu, v.Uncertainty["meanHu"])
	if v.Spleen != nil {
		l.add("spleenMeanHu", &v.Spleen.MeanHu, v.Spleen.Uncertainty["meanHu"])
	}
	l.add("liverMinusSpleenHu", v.LiverMinusSpleenHu, v.Uncertainty["liverMinusSpleenHu"])
	l.add("liverToSpleenRatio", v.LiverToSpleenRatio, v.Uncertainty["liverToSpleenRatio"])
}

func (l *dicomMeasures) addPancreas(p *dicomPancreasDensity) {
	l.add("pancreasBodyThicknessMm", &p.BodyThicknessMm, p.Uncertainty["bodyThicknessMm"])
	l.add("pancreasTailThicknessMm", &p.TailThicknessMm, p.Uncertainty["tailThicknessMm"])
	l.add("spleenMeanHu", p.SpleenMeanHu, p.Uncertainty["spleenMeanHu"])
	l.add("pancreasMinusSpleenHu", p.PancreasMinusSpleenHu, p.Uncertainty["pancreasMinusSpleenHu"])
}

// addOrgan adds what a review says about an organ, without its findings.
func (r *dicomReport) addOrgan(a *dicomReviewAnswer, mask *dicomMaskInfo, seriesRef string, others []dicomOutline) {
	var l dicomMeasures
	if v := mask.VolumeMm3; v != nil {
		l.add("volumeMl", new(roundTo(*v/1000, 2)), a.Uncertainty["volumeMm3"].Times(1e-3, 2))
	}
	l.addDensity(&a.Density, a.Uncertainty["meanHu"])
	if a.Noise != nil {
		l.add("noiseSdHu", &a.Noise.SdHu, nil)
	}
	l.addShape(&a.Shape)
	organ := dicomReportOrgan{
		Organ: dicomReportOrgans[a.Organ], SeriesRef: seriesRef, MaskKey: mask.Key, Method: mask.Method, Located: mask.located() != "",
		Source: mask.source(), Model: mask.model(), OtherOutlines: others,
		Confidence: mask.Confidence, Incomplete: mask.Incomplete, OverTime: a.reportOverTime(), Notes: []string{},
		References: a.References,
	}
	organ.Notes = append(organ.Notes, outlineCaveat(mask))
	if mask.Incomplete {
		organ.Notes = append(organ.Notes, dicomCaveatIncomplete)
	}
	if a.ContrastReason != "" {
		organ.Notes = append(organ.Notes, "Dense foci cannot be told: "+a.ContrastReason+".")
	}
	if d := a.LiverDensity; d != nil {
		l.addLiver(&d.dicomLiverValues)
		l.add("partSpreadHu", &d.PartSpreadHu, nil)
		if d.ContrastReason != "" {
			organ.Notes = append(organ.Notes, "Nothing is suggested from the density of the liver: "+d.ContrastReason+".")
		}
	}
	if caveat := dicomOrganCaveats[locate.Organ(a.Organ)]; caveat != "" && organ.Located {
		organ.Notes = append(organ.Notes, caveat)
	}
	if p := a.PancreasDensity; p != nil {
		l.addPancreas(p)
		organ.Notes = append(organ.Notes, p.Caveats...)
	}
	for _, caveat := range a.Caveats {
		if isoDate.MatchString(caveat) { // about one organ and date
			organ.Notes = append(organ.Notes, caveat)
		} else {
			r.Limits = appendNew(r.Limits, caveat)
		}
	}
	organ.Measures = l
	r.Organs = append(r.Organs, organ)
	if a.Novelty != nil {
		r.addReferences(organ.Organ, a.Novelty.Sets)
	}
}

// outlineCaveat says how the outline of an organ was made.
func outlineCaveat(mask *dicomMaskInfo) string {
	switch {
	case mask.Made != nil:
		return dicomCaveatSegmenter
	case mask.located() != "":
		return dicomCaveatLocated
	case mask.Method == dicomMaskGrown:
		return dicomCaveatGrown
	}
	return dicomCaveatImported
}

// addReferences lists the sets an organ was compared with by vectors.
func (r *dicomReport) addReferences(organ string, sets []dicomNoveltySet) {
	for _, set := range sets {
		r.References = append(r.References, dicomReportReference{
			organ, set.Name, set.ReferenceSize, set.InsufficientReference, set.Reason, set.Demographics, set.ExpectedFalseMarkRate,
		})
	}
}

// value finds a measure of an organ, nil when it has none of that name.
func (o *dicomReportOrgan) value(name string) *dicomReportMeasure {
	for i := range o.Measures {
		if o.Measures[i].Name == name {
			return &o.Measures[i]
		}
	}
	return nil
}

// sidesError is the error of a difference of two sides, nil when one has none.
func sidesError(digits int, a, b *dicomReportMeasure) *stats.Uncertainty {
	if a.Uncertainty == nil || b.Uncertainty == nil {
		return nil
	}
	return stats.Combine(digits, stats.Of(stats.SourceFirst, a.Uncertainty), stats.Of(stats.SourceSecond, b.Uncertainty))
}

// compareKidneys sets the left kidney against the right one, when the scan holds
// both as a whole.
func (r *dicomReport) compareKidneys() {
	var left, right *dicomReportOrgan
	for i := range r.Organs {
		switch o := &r.Organs[i]; {
		case o.Incomplete:
		case o.Organ == "left kidney":
			left = o
		case o.Organ == "right kidney":
			right = o
		}
	}
	if left == nil || right == nil {
		return
	}
	var l dicomMeasures
	if a, b := left.value("volumeMl"), right.value("volumeMl"); a != nil && b != nil {
		l.add("volumeDifferenceMl", new(roundTo(a.Value-b.Value, 2)), sidesError(2, a, b))
		l.add("volumeRatio", new(roundTo(a.Value/b.Value, 2)), stats.Ratio(2, a.Value, b.Value, a.Uncertainty, b.Uncertainty))
	}
	a, b := left.value("meanHu"), right.value("meanHu")
	l.add("meanDifferenceHu", new(roundTo(a.Value-b.Value, 1)), sidesError(1, a, b))
	r.KidneyAsymmetry = l
}

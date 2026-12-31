package main

import (
	"math"

	"mddb/internal/locate"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// The pancreas in a review: how thick the outlined part is, and its density next
// to that of the spleen of the same series.

const (
	dicomCaveatPancreasDensity = "Fat between the lobes lowers the density of the pancreas, and contrast agent changes it. " +
		"The width of its duct is not measured: without contrast agent it is not told from the tissue around it."
	dicomCaveatNoSpleen = "There is no usable mask of the spleen in the series, so the density of the pancreas is not compared with it."
)

// dicomPancreasDensity describes the outlined body and tail.
type dicomPancreasDensity struct {
	// BodyThicknessMm and TailThicknessMm are the diameters of the largest balls
	// that fit into the half at the middle of the body and into that at the side.
	BodyThicknessMm float64 `json:"bodyThicknessMm"`
	TailThicknessMm float64 `json:"tailThicknessMm"`
	MeanHu          float64 `json:"meanHu"`
	// SpleenMaskKey and the values after it are absent without a spleen.
	SpleenMaskKey         string      `json:"spleenMaskKey,omitempty"`
	SpleenMeanHu          *float64    `json:"spleenMeanHu,omitempty"`
	PancreasMinusSpleenHu *float64    `json:"pancreasMinusSpleenHu,omitempty"`
	Uncertainty           dicomErrors `json:"uncertainty"`
	// Beyond says whether the difference from the spleen exceeds its error.
	Beyond  dicomBeyond `json:"beyondMeasurementError"`
	Caveats []string    `json:"caveats"`
}

// reviewPancreas adds it to the answer for a mask of the pancreas.
func (s *Server) reviewPancreas(q *dicomReviewRequest, own *dicomReviewed, answer *dicomReviewAnswer) error {
	if own.kind != review.Pancreas {
		return nil
	}
	mean := own.mask.Errors.meanHu
	p := &dicomPancreasDensity{
		BodyThicknessMm: own.thickness.MiddleMm, TailThicknessMm: own.thickness.SideMm, MeanHu: roundTo(own.mask.MeanHu, 1),
		Uncertainty: dicomErrors{"bodyThicknessMm": own.thickness.Error, "tailThicknessMm": own.thickness.Error, "meanHu": mean},
		Beyond:      dicomBeyond{}, Caveats: []string{dicomCaveatPancreasDensity},
	}
	masks, err := s.currentMasksOf(q.Collection, own.mask.SeriesKey)
	for i := range masks {
		m := &masks[i]
		if p.SpleenMaskKey != "" || m.Focus != nil || m.digest != own.mask.digest || dicomOrganOf("", m) != string(locate.Spleen) {
			continue
		}
		p.SpleenMaskKey, p.SpleenMeanHu = m.Key, new(roundTo(m.MeanHu, 1))
		p.PancreasMinusSpleenHu = new(roundTo(own.mask.MeanHu-m.MeanHu, 1))
		p.Uncertainty["spleenMeanHu"] = m.Errors.meanHu
		if mean != nil && m.Errors.meanHu != nil {
			p.Uncertainty["pancreasMinusSpleenHu"] = stats.Combine(1, stats.Of(stats.SourceFirst, mean), stats.Of(stats.SourceSecond, m.Errors.meanHu))
		}
		p.Beyond = p.Uncertainty.beyond(map[string]float64{"pancreasMinusSpleenHu": math.Abs(*p.PancreasMinusSpleenHu)})
	}
	if p.SpleenMaskKey == "" {
		p.Caveats = append(p.Caveats, dicomCaveatNoSpleen)
	}
	p.Uncertainty.known()
	answer.PancreasDensity = p
	return err
}

package main

import "mddb/internal/review"

// The density of a liver in the request and the answer of a review.

// dicomLiverRequest are the limits of a review for the density of the liver.
type dicomLiverRequest struct {
	LiverMinMeanHu           *float64 `json:"liverMinMeanHu,omitempty"`
	LiverMaxBelowSpleenHu    *float64 `json:"liverMaxBelowSpleenHu,omitempty"`
	LiverMinPartDifferenceHu *float64 `json:"liverMinPartDifferenceHu,omitempty"`
}

func (q *dicomLiverRequest) limits() []dicomReviewLimit {
	return []dicomReviewLimit{
		{"liverMinMeanHu", &q.LiverMinMeanHu, 40, -100, 200},
		{"liverMaxBelowSpleenHu", &q.LiverMaxBelowSpleenHu, 10, 0, 200},
		{"liverMinPartDifferenceHu", &q.LiverMinPartDifferenceHu, 10, 1, 200},
	}
}

// dicomLiverValues are what is measured at one date.
type dicomLiverValues struct {
	MeanHu   float64 `json:"meanHu"`
	MedianHu float64 `json:"medianHu"`
	// VolumeMl is that of the tissue measured, not of the liver.
	VolumeMl float64 `json:"volumeMl"`
	// Spleen, and the values that need it, are absent when the series has no
	// usable mask of it.
	Spleen             *dicomSpleenValues `json:"spleen,omitempty"`
	LiverMinusSpleenHu *float64           `json:"liverMinusSpleenHu,omitempty"`
	LiverToSpleenRatio *float64           `json:"liverToSpleenRatio,omitempty"`
	Kvp                *float64           `json:"kvp,omitempty"`
	// Contrast is yes, no or unknown, from the study or from the density of
	// the kidneys and the spleen.
	Contrast string `json:"contrast"`
	// ContrastLimitsDensity: nothing is suggested, for ContrastReason.
	ContrastLimitsDensity bool   `json:"contrastLimitsDensity"`
	ContrastReason        string `json:"contrastReason,omitempty"`
	// Uncertainty is that of meanHu, liverMinusSpleenHu and liverToSpleenRatio.
	Uncertainty dicomErrors `json:"uncertainty"`
}

type dicomSpleenValues struct {
	MaskKey  string  `json:"maskKey"`
	MeanHu   float64 `json:"meanHu"`
	MedianHu float64 `json:"medianHu"`
	VolumeMl float64 `json:"volumeMl"`
	// Uncertainty is that of meanHu.
	Uncertainty dicomErrors `json:"uncertainty"`
}

// dicomLiverDensity is the part of a review about the density of a liver.
type dicomLiverDensity struct {
	dicomLiverValues

	Parts []review.TissuePart `json:"parts"`
	// PartSpreadHu is the largest less the smallest median of the parts.
	PartSpreadHu float64            `json:"partSpreadHu"`
	Suggestions  []review.LowLiver  `json:"suggestions"`
	Dates        []dicomLiverAtDate `json:"dates"`
	Changes      []dicomLiverChange `json:"changes"`
	Rules        dicomLiverRules    `json:"rules"`
}

type dicomLiverAtDate struct {
	StudyDate string `json:"studyDate"`
	SeriesKey string `json:"seriesKey"`
	MaskKey   string `json:"maskKey"`
	Current   bool   `json:"current"`
	dicomLiverValues
}

type dicomLiverChange struct {
	FromDate                     string   `json:"fromDate"`
	ToDate                       string   `json:"toDate"`
	MeanDifferenceHu             float64  `json:"meanDifferenceHu"`
	LiverMinusSpleenDifferenceHu *float64 `json:"liverMinusSpleenDifferenceHu,omitempty"`
	// KvpDiffers is true also when a tube voltage is not known.
	KvpDiffers bool `json:"kvpDiffers"`
	// Uncertainty and Beyond are by the names of the differences.
	Uncertainty dicomErrors `json:"uncertainty"`
	Beyond      dicomBeyond `json:"beyondMeasurementError"`
	Limits      []string    `json:"limits"`
}

type dicomLiverRules struct {
	LiverMinMeanHu           float64 `json:"liverMinMeanHu"`
	LiverMaxBelowSpleenHu    float64 `json:"liverMaxBelowSpleenHu"`
	LiverMinPartDifferenceHu float64 `json:"liverMinPartDifferenceHu"`
}

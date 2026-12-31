package main

import (
	"mddb/internal/reference"
	"mddb/internal/register"
	"mddb/internal/stats"
	"mddb/internal/stonefacts"
)

// The answer of a review. Its lists are candidates for a person to look at.

// dicomReviewAnswer describes a structure, with candidates for review.
type dicomReviewAnswer struct {
	Collection string         `json:"collection"`
	Key        string         `json:"key"`
	StudyDate  string         `json:"studyDate"`
	Mask       *dicomUsedMask `json:"mask"`
	// Organ is what the mask was taken for; absent for another structure.
	Organ   string        `json:"organ,omitempty"`
	Density stats.Density `json:"density"`
	// Noise is absent when no part of the structure is large enough for it.
	Noise *dicomNoise `json:"noise,omitempty"`
	// Uncertainty is that of volumeMm3 of the mask and meanHu.
	Uncertainty dicomErrors `json:"uncertainty"`
	// Shape is that of the structure with holes filled.
	Shape dicomShape `json:"shape"`
	// FilledVolumeMl is the volume with enclosed holes and hollows.
	FilledVolumeMl float64 `json:"filledVolumeMl"`
	// Registration says how the mask lies on the reference; absent without one.
	Registration *register.Report `json:"registration,omitempty"`

	Candidates      []dicomReviewRegion `json:"candidates"`
	CandidatesTotal int                 `json:"candidatesTotal"`

	// ContrastLimitsDenseFoci: dense voxels cannot be read as foci, for the
	// reason in ContrastReason.
	ContrastLimitsDenseFoci bool   `json:"contrastLimitsDenseFoci"`
	ContrastReason          string `json:"contrastReason,omitempty"`
	// DenseFoci are those of a kidney, the gallbladder, the urinary bladder or
	// the pancreas, FocusHistory the same
	// over the dates.
	DenseFoci    []dicomDenseFocus   `json:"denseFoci"`
	FocusHistory []dicomFocusHistory `json:"focusHistory"`

	Dates   []dicomReviewDateAnswer `json:"dates"`
	Changes []dicomReviewChange     `json:"changes"`

	// LiverDensity is there for a mask of the liver that is large enough.
	LiverDensity *dicomLiverDensity `json:"liverDensity,omitempty"`

	// PancreasDensity is there for a mask of the pancreas.
	PancreasDensity *dicomPancreasDensity `json:"pancreasDensity,omitempty"`

	// References are the volume of the organ and the density of a liver beside
	// published values, absent where there are none.
	References []reference.Assessment `json:"references,omitempty"`

	// Novelty is what the comparison by vectors found; absent when it was not
	// asked for.
	Novelty *dicomNovelty `json:"novelty,omitempty"`

	Rules      dicomReviewRules `json:"rules"`
	Caveats    []string         `json:"caveats"`
	Disclaimer string           `json:"disclaimer"`

	// stoneLimits name the other dates with more dense foci than were measured as
	// stones. The report has them from here, the caveats say the same.
	stoneLimits []string
}

// dicomReviewRegion is a part of the structure with another density.
type dicomReviewRegion struct {
	// Direction is lower or higher.
	Direction    string  `json:"direction"`
	VolumeMl     float64 `json:"volumeMl"`
	MeanHu       float64 `json:"meanHu"`
	DifferenceHu float64 `json:"differenceHu"`
	Z            float64 `json:"z"`
	// Uncertainty is that of volumeMl and meanHu.
	Uncertainty dicomErrors `json:"uncertainty"`
	dicomPlaced
	dicomMeasuredPart
}

// dicomShape describes the form of a structure.
type dicomShape struct {
	// ExtentMm is that along the columns, rows and slices.
	ExtentMm   [3]float64 `json:"extentMm"`
	SurfaceMm2 float64    `json:"surfaceMm2"`
	// Sphericity is the surface of a ball of the same volume over SurfaceMm2.
	Sphericity float64 `json:"sphericity"`
	// Uncertainty is that of extentMm, surfaceMm2 and sphericity.
	Uncertainty dicomErrors `json:"uncertainty"`
}

// dicomPlaced is where something lies.
type dicomPlaced struct {
	Centre dicomSeed `json:"centre"`
	// CentreMm is in the axes of the patient, ReferenceMm the same place in the
	// frame of the reference.
	CentreMm    register.Vec  `json:"centreMm"`
	ReferenceMm *register.Vec `json:"referenceMm,omitempty"`
	Bounds      dicomIndexBox `json:"bounds"`
}

// dicomDenseFocus is a dense group of voxels.
type dicomDenseFocus struct {
	dicomPlaced

	// SizeMm is the extent along the columns, rows and slices.
	SizeMm        [3]float64 `json:"sizeMm"`
	MaxDiameterMm float64    `json:"maxDiameterMm"`
	VolumeMm3     float64    `json:"volumeMm3"`
	// Voxels are those above the threshold; the rest is measured on the voxels
	// above the middle between the organ and the dense part of the focus, but
	// MaxHu and MeanHu.
	Voxels      int             `json:"voxels"`
	MaxHu       float64         `json:"maxHu"`
	MeanHu      float64         `json:"meanHu"`
	CoreHu      float64         `json:"coreHu"`
	DensityBand string          `json:"densityBand"`
	Position    dicomFocusPlace `json:"position"`
	Suggestion  string          `json:"suggestion"`
	Confidence  float64         `json:"confidence"`
	Reasons     []string        `json:"reasons"`
	// Uncertainty is that of the values of the same names.
	Uncertainty dicomFocusErrors `json:"uncertainty"`
	dicomMeasuredPart
	// MaskKey is the mask this focus was stored as; absent when it was not.
	MaskKey string `json:"maskKey,omitempty"`
	// StoneFacts measure a focus of a kidney as a possible stone; StoneFactsReason
	// says why they are absent.
	StoneFacts       *stonefacts.Facts `json:"stoneFacts,omitempty"`
	StoneFactsReason string            `json:"stoneFactsReason,omitempty"`
}

// dicomFocusPlace is where in the organ a focus lies.
type dicomFocusPlace struct {
	Region string `json:"region"`
	Third  string `json:"third"`
}

// dicomFocusHistory is one focus over the dates.
type dicomFocusHistory struct {
	// CentreMm is where it was first seen, in the frame of the reviewed series.
	CentreMm register.Vec       `json:"centreMm"`
	Dates    []dicomFocusAtDate `json:"dates"`
	// History has the changes of size, volume, density and place of a focus of a
	// kidney; absent when it was measured at no date.
	History *stonefacts.History `json:"history,omitempty"`
}

type dicomFocusAtDate struct {
	StudyDate string `json:"studyDate"`
	SeriesKey string `json:"seriesKey"`
	MaskKey   string `json:"maskKey"`
	// State is present, absent, ambiguous or notAssessed.
	State          string           `json:"state"`
	Focus          *dicomDenseFocus `json:"focus,omitempty"`
	DisplacementMm *float64         `json:"displacementMm,omitempty"`
	// Uncertainty is that of displacementMm.
	Uncertainty dicomErrors `json:"uncertainty,omitempty"`
	Beyond      dicomBeyond `json:"beyondMeasurementError,omitempty"`
	// Change is absent at the first date the focus is seen at.
	Change *dicomFocusChange `json:"change,omitempty"`
	// Classification is detected, raisedDensity, notRaised or notAssessable, the
	// last for Reason; Place is what the scan shows where the focus lies at the
	// nearest date it was seen at, also where no focus was found.
	Classification string           `json:"classification"`
	Reason         string           `json:"reason,omitempty"`
	Place          *dicomFocusProbe `json:"place,omitempty"`

	// shared is the place in the frame the dates share, nil without a focus.
	shared *dicomSharedPlace
	// stone is what was measured of the focus as a possible stone, nil for nothing.
	stone *stonefacts.Facts
	// assessed: the date can be laid on the others.
	assessed bool
}

// dicomReviewDateAnswer is a date with a mask of the same label.
type dicomReviewDateAnswer struct {
	StudyDate string   `json:"studyDate"`
	SeriesKey string   `json:"seriesKey"`
	MaskKey   string   `json:"maskKey"`
	VolumeMl  *float64 `json:"volumeMl,omitempty"`
	MeanHu    float64  `json:"meanHu"`
	// Uncertainty is that of volumeMl and meanHu.
	Uncertainty dicomErrors `json:"uncertainty"`
	Current     bool        `json:"current"`
}

// dicomReviewChange is the change from one date to the next.
type dicomReviewChange struct {
	FromDate           string   `json:"fromDate"`
	ToDate             string   `json:"toDate"`
	FromMaskKey        string   `json:"fromMaskKey"`
	ToMaskKey          string   `json:"toMaskKey"`
	VolumeDifferenceMl *float64 `json:"volumeDifferenceMl,omitempty"`
	VolumePercent      *float64 `json:"volumePercent,omitempty"`
	MeanDifferenceHu   float64  `json:"meanDifferenceHu"`
	// Uncertainty and Beyond are by the names of the values above. Within lists
	// the values that changed by no more than their error.
	Uncertainty dicomErrors `json:"uncertainty"`
	Beyond      dicomBeyond `json:"beyondMeasurementError"`
	Within      []string    `json:"withinMeasurementError"`
	// Flagged names what reached its threshold and lies beyond the error; Limits
	// says why the two scans compare badly, and then nothing is flagged.
	Flagged []string `json:"flagged"`
	Limits  []string `json:"limits"`
}

// dicomReviewRules are the numbers the review ran with.
type dicomReviewRules struct {
	MinZ                   float64 `json:"minZ"`
	MinVolumeMl            float64 `json:"minVolumeMl"`
	MinVolumeChangePercent float64 `json:"minVolumeChangePercent"`
	MinMeanChangeHu        float64 `json:"minMeanChangeHu"`
	// DenseMinHu is above the value asked for when the noise reaches that high.
	DenseMinHu     float64 `json:"denseMinHu"`
	DenseMinVoxels int     `json:"denseMinVoxels"`
	// RaisedMinZ and RaisedMinDifferenceHu are from when on the density at the
	// place of a focus counts as raised.
	RaisedMinZ            float64 `json:"raisedMinZ"`
	RaisedMinDifferenceHu float64 `json:"raisedMinDifferenceHu"`
	// MeasurementErrorFactor times its uncertainty is what a change must exceed.
	MeasurementErrorFactor float64 `json:"measurementErrorFactor"`
}

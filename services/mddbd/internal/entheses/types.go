package entheses

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
	"mddb/internal/spine"
)

type (
	// Vec is a place in the axes of the patient, in mm.
	Vec = trunk.Vec
	// Value is a measurement with its error.
	Value = measured.Value
	// Place is a point in the series and in the patient.
	Place = spine.Place
	// Series is a CT series.
	Series = spine.Series
)

// Input is a series with what is already known about it.
type Input struct {
	Series Series
	// Vessels are known arteries and veins; it may be empty.
	Vessels []Vessel
	// ContrastAgent is what the series states, nil when it states nothing.
	ContrastAgent *bool
}

// Vessel is a place on the middle line of a vessel with its radius.
type Vessel struct {
	Mm       Vec
	RadiusMm float64
}

// The values of Entheses.Status.
const (
	// StatusAssessed: every site lies in the scan and was looked at.
	StatusAssessed = "assessed"
	// StatusPartly: some sites were not; Sites says which.
	StatusPartly = "partlyAssessed"
	// StatusNotAssessable: the scan does not allow an answer.
	StatusNotAssessable = "notAssessable"
)

// The values of Side.
const (
	SideRight  = "right"
	SideLeft   = "left"
	SideMiddle = "middle"
)

// Entheses is the result of Analyse.
type Entheses struct {
	Status string `json:"status"`
	// Statement says the status in words, with what it does not mean.
	Statement      string          `json:"statement"`
	Reasons        []Reason        `json:"reasons"`
	PlacesToReview []PlaceToReview `json:"placesToReview"`
	// Foci are the dense objects near the sites, those worth a look first.
	Foci []Focus `json:"foci"`
	// Sites are all attachment sites that are looked for.
	Sites     []Site    `json:"sites"`
	Iliopsoas Iliopsoas `json:"iliopsoas"`
	// BowelContent counts dense objects beside gas, which are left out as content
	// of the bowel.
	BowelContent int `json:"denseObjectsBesideGas"`
	// ThresholdHu is the value from which a cell counted as dense, SoftTissueHu and
	// NoiseHu what it was taken from.
	ThresholdHu  float64 `json:"thresholdHu"`
	SoftTissueHu float64 `json:"softTissueHu"`
	NoiseHu      float64 `json:"noiseHu"`
	// Heads are the middles of the femoral heads, the right one first.
	Heads         []Place  `json:"femoralHeads"`
	Assessed      []string `json:"assessed"`
	NotAssessed   []string `json:"notAssessed"`
	Warnings      []string `json:"warnings"`
	Limits        []string `json:"limits"`
	SliceMm       float64  `json:"sliceMm"`
	InPlaneMm     float64  `json:"inPlaneMm"`
	ContrastAgent *bool    `json:"contrastAgent"`
	Options       Options  `json:"options"`
}

// Reason is a code with a sentence.
type Reason struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// The values of Reason.Code.
const (
	ReasonNoPelvis = "pelvisNotFound"
	ReasonCoarse   = "scanTooCoarse"
)

// The names of the sites.
const (
	SiteIliacCrest        = "iliacCrest"
	SiteSuperiorSpine     = "anteriorSuperiorIliacSpine"
	SiteInferiorSpine     = "anteriorInferiorIliacSpine"
	SiteIschium           = "ischialTuberosity"
	SiteGreaterTrochanter = "greaterTrochanter"
	SiteLesserTrochanter  = "lesserTrochanter"
	SiteSymphysis         = "pubicSymphysis"
	SiteIliopsoasTendon   = "iliopsoasTendon"
	reasonSiteOutside     = "the scan does not show the whole site"
	reasonSiteNotFound    = "the site was not found on the bone"
)

// Site is a bony place where tendons are attached, or the course of one.
type Site struct {
	Name string `json:"name"`
	Side string `json:"side"`
	// Assessed: the site lies in the scan. Reason says why not.
	Assessed bool   `json:"assessed"`
	Reason   string `json:"reason,omitempty"`
	// Place is the middle of the site, nil when it was not found.
	Place *Place `json:"place"`
	// Foci counts the foci listed for the site.
	Foci int `json:"foci"`

	marks []Vec
}

// The values of Focus.Kind.
const (
	// KindCalcification lies in the soft tissue, separate from bone.
	KindCalcification = "possibleTendonCalcification"
	// KindAtBone is an outgrowth of the bone, or calcium that cannot be told from it.
	KindAtBone = "continuousWithBone"
	// KindVascular may be the wall of a vessel.
	KindVascular = "mayBeVascular"
	// KindPhlebolith may be a vein stone.
	KindPhlebolith = "possiblePhlebolith"
)

// Focus is a dense object near a site.
type Focus struct {
	closeup.Focus

	Kind string `json:"kind"`
	Site string `json:"site"`
	Side string `json:"side"`
	// SiteDistanceMm is the way from the middle of the focus to the site.
	SiteDistanceMm float64 `json:"siteDistanceMm"`
	// DistanceToBoneMm is the gap between the focus and the nearest bone, 0 for
	// KindAtBone.
	DistanceToBoneMm Value `json:"distanceToBoneMm"`
	// GapHu is the least value between the focus and the bone, nil without a gap.
	GapHu *float64 `json:"gapHu"`
	// SeparateConfidence, 0 to 1, says how clearly the focus is separate from bone.
	// It is no probability.
	SeparateConfidence float64 `json:"separateFromBoneConfidence"`
	// Confidence, 0 to 0.9, says how clearly the focus meets the rules for Kind.
	Confidence float64  `json:"confidence"`
	Reasons    []string `json:"reasons"`
	// FromHeadMm is the way from the femoral head of the side, for Compare.
	FromHeadMm Vec `json:"fromFemoralHeadMm"`
}

// PlaceToReview is a suggestion for a clinician to look at.
type PlaceToReview struct {
	Kind         string           `json:"kind"`
	Site         string           `json:"site"`
	Side         string           `json:"side"`
	Centre       Place            `json:"centre"`
	Measurements map[string]Value `json:"measurements"`
	Reasons      []string         `json:"reasons"`
	Confidence   float64          `json:"confidence"`
}

// The keys of PlaceToReview.Measurements.
const (
	MeasureLongest  = "longestMm"
	MeasureVolume   = "volumeMm3"
	MeasureMeanHu   = "meanHu"
	MeasureDistance = "distanceToBoneMm"
)

// Iliopsoas are the cross-sections of both muscles at one height.
type Iliopsoas struct {
	// Level says in words where the section lies, and AboveHeadsMm how far above
	// the middles of the femoral heads.
	Level        string  `json:"level"`
	AboveHeadsMm float64 `json:"aboveFemoralHeadsMm"`
	Right        Muscle  `json:"right"`
	Left         Muscle  `json:"left"`
	// AreaDifference and DensityDifference are left minus right, nil when a side was
	// not measured.
	AreaDifference    *Difference `json:"areaDifferenceCm2"`
	DensityDifference *Difference `json:"densityDifferenceHu"`
}

// Muscle is the cross-section of one side.
type Muscle struct {
	Centre *Place `json:"centre"`
	// AreaCm2 is nil when the muscle cannot be told from what touches it, for Reason.
	AreaCm2 *Value `json:"areaCm2"`
	// MeanHu is the density without the edge.
	MeanHu *Value `json:"meanHu"`
	Reason string `json:"reason,omitempty"`
}

// Difference is a difference between the sides.
type Difference struct {
	Value
	// Percent of the mean of both sides.
	Percent float64 `json:"percent"`
	// BeyondMeasurementError: the difference is larger than Factor times its error.
	BeyondMeasurementError bool `json:"beyondMeasurementError"`
}

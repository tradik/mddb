package appendix

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/bowel"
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
	// Check is one condition the confidence is made of.
	Check = bowel.Check
)

// Input is a series with what is already known about it.
type Input struct {
	Series Series
	// Bowel is the result of package bowel for the same series, nil when it refused
	// the series. The caecum is taken from it.
	Bowel *bowel.Bowel
	// Spine gives the middle of the body and the height of the pelvic inlet; it may
	// be nil.
	Spine *spine.Spine
	// ContrastAgent is what the series states, nil when it states nothing.
	ContrastAgent *bool
}

// The values of Appendix.Status.
const (
	StatusFound = "found"
	// StatusUncertain: a tube that may be the appendix or a vessel, or a collapsed loop.
	StatusUncertain = "uncertain"
	// StatusNotFound: the scan would show it, and nothing like it was found.
	StatusNotFound = "notFound"
	// StatusNotAssessable: the scan does not allow an answer.
	StatusNotAssessable = "notAssessable"
)

// Appendix is the result of Analyse.
type Appendix struct {
	Status string `json:"status"`
	// Statement says the status in words, with what it does not mean.
	Statement string `json:"statement"`
	// Reasons say why the scan does not allow an answer, or what makes it weaker.
	Reasons []Reason `json:"reasons"`
	// Confidence, 0 to 1, is the share of Checks that were passed: how clearly the
	// structure looks like an appendix. It is no probability, and 0 without one.
	Confidence float64 `json:"confidence"`
	Checks     []Check `json:"checks"`
	// OtherCandidates is the number of other tubes that look about as much like it.
	OtherCandidates int             `json:"otherCandidates"`
	PlacesToReview  []PlaceToReview `json:"placesToReview"`
	// Caecum is nil when it was not found.
	Caecum *Caecum `json:"caecum"`
	// What follows is about the structure that was found, for StatusFound and
	// StatusUncertain.
	Base     *Place `json:"base"`
	Tip      *Place `json:"tip"`
	LengthMm *Value `json:"lengthMm"`
	// LargestDiameterMm is the largest outer diameter along the tube.
	LargestDiameterMm *Value  `json:"largestDiameterMm"`
	LargestAt         *Place  `json:"largestAt"`
	Wall              Wall    `json:"wall"`
	Content           Content `json:"content"`
	// DenseContent are dense objects in the lumen.
	DenseContent []DenseContent `json:"denseContent"`
	Fat          Fat            `json:"fat"`
	FreeFluid    FreeFluid      `json:"freeFluid"`
	Position     Position       `json:"position"`
	// Centreline has a station about every 2 mm from the caecum to the tip.
	Centreline []Station `json:"centreline"`
	// Assessed and NotAssessed say what the result covers.
	Assessed    []string `json:"assessed"`
	NotAssessed []string `json:"notAssessed"`
	Warnings    []string `json:"warnings"`
	Limits      []string `json:"limits"`
	SliceMm     float64  `json:"sliceMm"`
	InPlaneMm   float64  `json:"inPlaneMm"`
	// ContrastAgent is what the series states.
	ContrastAgent *bool   `json:"contrastAgent"`
	Options       Options `json:"options"`
}

// Reason is a code with a sentence.
type Reason struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// The values of Reason.Code.
const (
	ReasonNoCaecum       = "caecumNotFound"
	ReasonCoarse         = "scanTooCoarse"
	ReasonNoContrast     = "noContrastAgent"
	ReasonContrastSilent = "contrastAgentNotStated"
	ReasonLittleFat      = "littleFatAroundCaecum"
	ReasonScanEnds       = "scanEndsAtCaecum"
)

// Caecum is the lowest part of the large bowel that was followed.
type Caecum struct {
	Lowest Place `json:"lowest"`
	// Basis is the class the bowel analysis gave it; see the Basis constants.
	Basis string `json:"basis"`
	// ContentMl is the gas and stool in it that was followed.
	ContentMl float64 `json:"contentMl"`
	// FatShare is the part of the surroundings that is fat, against which a thin
	// tube stands out.
	FatShare float64 `json:"fatShare"`
}

// Station is a cross-section of the tube.
type Station struct {
	Place   Place   `json:"place"`
	AlongMm float64 `json:"alongMm"`
	// DiameterMm is the outer diameter, nil where too little of the edge lies
	// against fat.
	DiameterMm *Value `json:"diameterMm"`
	// WallMm is nil where the wall cannot be told from the content.
	WallMm *float64 `json:"wallMm"`
	// ContentHu is the value in the middle, and Content its kind.
	ContentHu float64 `json:"contentHu"`
	Content   string  `json:"content"`
	// EdgeShare is the part of the circumference with an edge against fat.
	EdgeShare float64 `json:"edgeShare"`
}

// The values of Wall.Reason.
const (
	WallNoLumen  = "noLumenSeen"
	WallTooThin  = "thinnerThanTheScanResolves"
	WallNoOuter  = "noFatOutside"
	WallNotFound = "noAppendix"
)

// Wall is the thickness of the wall.
type Wall struct {
	// ThicknessMm is the median over the stations where it can be measured, nil
	// without enough of them, for Reason.
	ThicknessMm   *Value  `json:"thicknessMm"`
	Reason        string  `json:"reason,omitempty"`
	MeasuredShare float64 `json:"measuredShare"`
}

// The kinds of content.
const (
	ContentGas   = "gas"
	ContentFluid = "fluid"
	ContentDense = "dense"
	// ContentSoft: about as dense as the wall, or the lumen is collapsed.
	ContentSoft = "softTissueOrCollapsed"
)

// Content are the parts of the length with each kind of content.
type Content struct {
	GasShare   float64 `json:"gasShare"`
	FluidShare float64 `json:"fluidShare"`
	DenseShare float64 `json:"denseShare"`
	SoftShare  float64 `json:"softTissueOrCollapsedShare"`
}

// The values of DenseContent.Kind.
const (
	// KindAppendicolith is a compact object as dense as calcium in the lumen.
	KindAppendicolith = "possibleAppendicolith"
	// KindDense may be contrast agent, or an object that is not compact.
	KindDense = "denseContent"
)

// DenseContent is a dense object in the tube.
type DenseContent struct {
	closeup.Focus

	Kind string `json:"kind"`
	// AlongMm is the way from the caecum.
	AlongMm float64 `json:"alongMm"`
	// Confidence, 0 to 0.9, says how clearly it meets the rules in Reasons.
	Confidence float64  `json:"confidence"`
	Reasons    []string `json:"reasons"`
}

// Fat is the fat close around the tube, held against the fat of the same scan
// far from bowel.
type Fat struct {
	AroundHu     *Value `json:"aroundHu"`
	ReferenceHu  *Value `json:"referenceHu"`
	DifferenceHu *Value `json:"differenceHu"`
	// Raised: the difference is larger than its measurement error; nil when it was
	// not measured, for Reason.
	Raised *bool  `json:"raised"`
	Reason string `json:"reason,omitempty"`
}

// FreeFluid is fluid near the tube without a wall around it.
type FreeFluid struct {
	// Assessed is false without a structure to look around.
	Assessed bool          `json:"assessed"`
	Pockets  []FluidPocket `json:"pockets"`
	// InLoops counts the places with fluid in a wall, which are bowel or bladder.
	InLoops   int    `json:"fluidInAWall"`
	Statement string `json:"statement"`
}

// FluidPocket is one of them.
type FluidPocket struct {
	Centre     Place   `json:"centre"`
	VolumeMl   Value   `json:"volumeMl"`
	MeanHu     Value   `json:"meanHu"`
	DistanceMm float64 `json:"distanceMm"`
}

// The values of Position.Name.
const (
	PositionRetrocaecal = "retrocaecal"
	PositionSubcaecal   = "subcaecal"
	PositionPelvic      = "pelvic"
)

// Position is where the tube runs, nil with a reason when that is not clear.
type Position struct {
	Name   *string `json:"name"`
	Reason string  `json:"reason,omitempty"`
}

// The values of PlaceToReview.Kind besides KindAppendicolith.
const (
	KindDiameter = "largeDiameter"
	KindFat      = "fatDensityRaised"
	KindFluid    = "possibleFreeFluid"
)

// The keys of PlaceToReview.Measurements.
const (
	MeasureDiameter   = "largestDiameterMm"
	MeasureLongest    = "longestMm"
	MeasureVolume     = "volumeMm3"
	MeasureMeanHu     = "meanHu"
	MeasureMaxHu      = "maxHu"
	MeasureDifference = "fatDifferenceHu"
	MeasureFluid      = "volumeMl"
)

// PlaceToReview is a suggestion for a clinician to look at.
type PlaceToReview struct {
	Kind         string           `json:"kind"`
	Centre       Place            `json:"centre"`
	Measurements map[string]Value `json:"measurements"`
	Reasons      []string         `json:"reasons"`
	// Confidence says how clearly the pictures show the place and is no
	// probability.
	Confidence float64 `json:"confidence"`
}

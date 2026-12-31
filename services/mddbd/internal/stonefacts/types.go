package stonefacts

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/stats"
)

// Vec is a place in the axes of the patient, in mm: x to the left, y to the
// back, z to the head.
type Vec = trunk.Vec

// The sides of the body.
const (
	SideLeft  = "left"
	SideRight = "right"
)

// Input is a dense focus in a series, with what is known about it.
type Input struct {
	Series spine.Series
	// Focus holds the voxels of the focus.
	Focus *segment.Mask
	// Reviewed is what the review that found the focus measured, so that both state the
	// same size with the same error. nil works it out from the outline here, for a
	// focus no review measured.
	Reviewed *Reviewed
	// Kidney holds those of its kidney, nil when it was not marked.
	Kidney *segment.Mask
	// CollectingSystem is an outline of the calyces, the renal pelvis and the
	// start of the ureter, nil when there is none. The package does not make one.
	CollectingSystem *segment.Mask
	// Side of the body. Empty takes it from the place of the focus.
	Side string
	// ContrastAgent is what the series says, nil when it says nothing.
	ContrastAgent *bool
	// Age and FociInKidney decide which published groups the patient belongs to; nil
	// when they are not known.
	Age          *AgeRange
	FociInKidney *int
}

// Reviewed are the volume and the largest diameter of a focus in a review.
type Reviewed struct {
	VolumeMm3, LargestDiameterMm float64
	VolumeError, DiameterError   *stats.Uncertainty
}

// AgeRange is the age as far as it is known, in years. To is nil without an upper end.
type AgeRange struct {
	From float64
	To   *float64
}

// Facts are the measurements of one focus.
type Facts struct {
	Side string `json:"side"`
	// Centre is the mean place of the voxels.
	Centre           spine.Place       `json:"centre"`
	Size             Size              `json:"size"`
	Density          Density           `json:"density"`
	SkinDistance     SkinDistance      `json:"skinDistance"`
	Position         Position          `json:"position"`
	CollectingSystem Collecting        `json:"collectingSystem"`
	PlanningFactors  []Factor          `json:"planningFactors"`
	OutcomeEstimates []OutcomeEstimate `json:"outcomeEstimates"`
	// Statement goes with every use of the factors and estimates.
	Statement string  `json:"statement"`
	Options   Options `json:"options"`

	// contrastUnknown: neither the series nor the images tell whether contrast agent
	// was given.
	contrastUnknown bool
}

// Axes are three diameters.
type Axes struct {
	LeftRightMm measured.Value `json:"leftRightMm"`
	FrontBackMm measured.Value `json:"frontBackMm"`
	HeadFeetMm  measured.Value `json:"headFeetMm"`
}

// Principal is the diameter along an axis of the focus itself.
type Principal struct {
	Mm        measured.Value `json:"mm"`
	Direction Vec            `json:"direction"`
}

// Size are the measures of the outline.
type Size struct {
	Voxels int `json:"voxels"`
	// LargestDiameterMm is the largest distance of two places of the focus, and
	// Ends are those places.
	LargestDiameterMm measured.Value `json:"largestDiameterMm"`
	Ends              [2]Vec         `json:"endsMm"`
	// Principal are the diameters along the axes of the focus, the longest first.
	Principal [3]Principal   `json:"principal"`
	Patient   Axes           `json:"patientAxes"`
	VolumeMm3 measured.Value `json:"volumeMm3"`
	// EllipsoidVolumeMm3 is π/6 times the three diameters along the axes of the
	// patient, as published scores use it.
	EllipsoidVolumeMm3 measured.Value `json:"ellipsoidVolumeMm3"`
	// Sphericity is the surface of a ball of the same volume by that of the focus:
	// 1 for a ball. Nil for a focus of few voxels.
	Sphericity       *float64 `json:"sphericity"`
	SphericityReason string   `json:"sphericityReason,omitempty"`
	// VoxelMm is the size of a voxel along the slices, rows and columns; the slice
	// thickness when that is larger.
	VoxelMm [3]float64 `json:"voxelMm"`
	// ThresholdHu is about the density at the edge, and ThresholdStepHu how far it
	// was moved to see what depends on it.
	ThresholdHu     float64 `json:"thresholdHu"`
	ThresholdStepHu float64 `json:"thresholdStepHu"`
}

// The values of Density.Bias.
const (
	BiasNone = "none"
	// BiasLow: the measured density is lower than that of the material, because
	// voxels at the edge hold tissue as well.
	BiasLow = "low"
)

// Density describes the values of the focus in HU.
type Density struct {
	MeanHu   measured.Value `json:"meanHu"`
	MedianHu measured.Value `json:"medianHu"`
	MaxHu    measured.Value `json:"maxHu"`
	SdHu     measured.Value `json:"sdHu"`
	// CoreHu is the mean without the outermost voxels, nil for a focus too small
	// to have such a part.
	CoreHu     *measured.Value `json:"coreHu"`
	CoreReason string          `json:"coreReason,omitempty"`
	// CoreRimDifferenceHu is the mean of the core less that of the rim.
	CoreRimDifferenceHu *measured.Value `json:"coreRimDifferenceHu"`
	// MeanReliable: the focus is at least MinReliableDiameterMm in all
	// directions. Bias says which way the mean is off otherwise.
	MeanReliable          bool    `json:"meanReliable"`
	MinReliableDiameterMm float64 `json:"minReliableDiameterMm"`
	Bias                  string  `json:"bias"`
	// NoiseSdHu is the spread of the values in even tissue nearby, nil when there
	// was none.
	NoiseSdHu    *float64 `json:"noiseSdHu"`
	BackgroundHu float64  `json:"backgroundHu"`
	// Saturated: voxels are at the end of the scale of the scan, so their density
	// can be higher.
	Saturated       bool `json:"saturated"`
	SaturatedVoxels int  `json:"saturatedVoxels"`
	// ContrastLimits: contrast agent hides the density of the focus or looks like
	// a focus.
	ContrastLimits bool   `json:"contrastLimits"`
	ContrastReason string `json:"contrastReason,omitempty"`
}

// The reasons for a missing distance.
const (
	ReasonSkinOutsideField = "skinOutsideField"
	ReasonNoTrunk          = "noTrunk"
	ReasonNotAllRays       = "notAllRays"
)

// Ray is a line in the cross-section from the focus to the skin.
type Ray struct {
	// AngleDegrees is measured from the left-right axis of the patient towards the
	// back: 0 runs to the side, 90 straight to the back.
	AngleDegrees float64 `json:"angleDegrees"`
	// DistanceMm is nil when the skin was not reached, for Reason.
	DistanceMm *measured.Value `json:"distanceMm"`
	Reason     string          `json:"reason,omitempty"`
	From       Vec             `json:"fromMm"`
	// Skin is where the ray leaves the body, or the scanned field.
	Skin Vec `json:"skinMm"`
	// What the ray passes, in mm. The lengths add up to the distance.
	FocusMm      float64 `json:"focusMm"`
	FatMm        float64 `json:"fatMm"`
	SoftTissueMm float64 `json:"softTissueMm"`
	BoneMm       float64 `json:"boneMm"`
	GasMm        float64 `json:"gasMm"`
	// CrossesBone says that bone lies in the way, and Bone which.
	CrossesBone bool   `json:"crossesBone"`
	Bone        string `json:"bone,omitempty"`
}

// The values of Ray.Bone.
const (
	BoneSpine = "spine"
	BoneOther = "ribOrOtherBone"
)

// SkinDistance is the distance from the centre of the focus to the skin.
type SkinDistance struct {
	Rays []Ray `json:"rays"`
	// MeanMm is that of the three rays, nil when one is missing.
	MeanMm *measured.Value `json:"meanMm"`
	Reason string          `json:"reason,omitempty"`
	// SpreadMm is the difference of the longest and the shortest ray.
	SpreadMm *float64 `json:"spreadMm"`
}

// The thirds of a kidney.
const (
	ThirdUpper  = "upper"
	ThirdMiddle = "middle"
	ThirdLower  = "lower"
)

// Position is where the focus lies in the kidney.
type Position struct {
	// Reason says why there is no position; the fields below are empty then.
	Reason string `json:"reason,omitempty"`
	// Third is that along the long axis of the kidney. ThirdsPossible lists more
	// than one when the focus lies at a border within the error.
	Third          string   `json:"third,omitempty"`
	ThirdsPossible []string `json:"thirdsPossible,omitempty"`
	// Along is the place on the long axis: 0 at the lower end, 1 at the upper.
	Along          *measured.Value `json:"along"`
	KidneyLengthMm *measured.Value `json:"kidneyLengthMm"`
	LongAxis       *Vec            `json:"longAxis"`
	// Region is one of the regions of package review.
	Region       string `json:"region,omitempty"`
	RegionReason string `json:"regionReason,omitempty"`
	// FromKidneyCentreMm leads from the middle of the kidney to the focus: along
	// the long axis, to the left and to the back.
	FromKidneyCentreMm *Vec `json:"fromKidneyCentreMm"`
}

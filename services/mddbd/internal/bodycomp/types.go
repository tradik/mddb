package bodycomp

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// Input is a series with what is known about it.
type Input struct {
	Series spine.Series
	// Spine gives the vertebral levels; nil when they were not found.
	Spine *spine.Spine
	// KidneyLowerPolesMm are the z of the lower ends of the kidneys, used for the
	// level when the names of the vertebrae are not certain.
	KidneyLowerPolesMm []float64
	// Position is how the patient lay: one of the Position constants. Empty takes
	// it from the way the pictures are turned.
	Position string
	// ContrastAgent is what the series says about contrast agent, nil when it
	// says nothing.
	ContrastAgent *bool
}

// The values of Body.Position.
const (
	PositionSupine    = "supine"
	PositionProne     = "prone"
	PositionLeftSide  = "leftSideDown"
	PositionRightSide = "rightSideDown"
	PositionUnknown   = "unknown"
)

// The values of Reference.Basis.
const (
	// BasisVertebra: the middle of the named vertebra, whose name is certain.
	BasisVertebra = "vertebra"
	// BasisKidneyPoles: the mean height of the lower ends of the kidneys.
	BasisKidneyPoles = "kidneyPoles"
	// BasisIliacCrest: CrestToLevelMm above the top of the iliac wings.
	BasisIliacCrest = "iliacCrest"
	// BasisMiddle: the middle of the measured part of the abdomen.
	BasisMiddle = "middleOfRange"
)

// Measures are the numbers of a cross-section. Areas are in cm².
type Measures struct {
	BodyAreaCm2 measured.Value `json:"bodyAreaCm2"`
	// CircumferenceMm is that of a tape around the outline, which spans hollows.
	CircumferenceMm    measured.Value `json:"circumferenceMm"`
	AnteroposteriorMm  measured.Value `json:"anteroposteriorMm"`
	TransverseMm       measured.Value `json:"transverseMm"`
	SubcutaneousFatCm2 measured.Value `json:"subcutaneousFatCm2"`
	VisceralFatCm2     measured.Value `json:"visceralFatCm2"`
	// VisceralToSubcutaneous is nil when one of the two is a lower bound or 0.
	VisceralToSubcutaneous *measured.Value `json:"visceralToSubcutaneous"`
	// IntermuscularFatCm2 is the fat between and in the muscles of the wall and
	// the back. It belongs to neither of the two above.
	IntermuscularFatCm2 measured.Value `json:"intermuscularFatCm2"`
	MuscleCm2           measured.Value `json:"muscleCm2"`
	// MuscleHu is the mean density of MuscleCm2, nil without muscle.
	MuscleHu *measured.Value `json:"muscleHu"`
	// OutlineCut: the body reaches beyond the scanned field.
	OutlineCut bool `json:"outlineCut"`
}

// Reference is where the areas are measured.
type Reference struct {
	// Level is the name of the vertebra, or of the one the rule aims at.
	Level        string  `json:"level"`
	LevelCertain bool    `json:"levelCertain"`
	Basis        string  `json:"basis"`
	ZMm          float64 `json:"zMm"`
	// Slice is the slice of the series closest to the level.
	Slice int `json:"slice"`
	// AtLevel is measured in 5 mm at the level, Slab is the mean over SlabMm to
	// each side.
	AtLevel Measures `json:"atLevel"`
	Slab    Measures `json:"slab"`
	SlabMm  float64  `json:"slabMm"`
}

// Step is one step of the profile, from the head to the feet.
type Step struct {
	ZMm                float64 `json:"zMm"`
	BodyAreaCm2        float64 `json:"bodyAreaCm2"`
	CircumferenceMm    float64 `json:"circumferenceMm"`
	SubcutaneousFatCm2 float64 `json:"subcutaneousFatCm2"`
	VisceralFatCm2     float64 `json:"visceralFatCm2"`
	MuscleCm2          float64 `json:"muscleCm2"`
	OutlineCut         bool    `json:"outlineCut"`
	// Counted: the step is part of Totals, which leave out the chest and the
	// legs.
	Counted bool `json:"counted"`
}

// Totals are volumes over a range of the abdomen.
type Totals struct {
	UpperZMm          float64        `json:"upperZMm"`
	LowerZMm          float64        `json:"lowerZMm"`
	BodyMl            measured.Value `json:"bodyMl"`
	SubcutaneousFatMl measured.Value `json:"subcutaneousFatMl"`
	VisceralFatMl     measured.Value `json:"visceralFatMl"`
}

// Body is what Analyse measured.
type Body struct {
	Reference Reference `json:"reference"`
	Profile   []Step    `json:"profile"`
	StepMm    float64   `json:"stepMm"`
	Totals    Totals    `json:"totals"`
	Position  string    `json:"position"`
	// ArmsBeside: arms lie beside the trunk in the measured range. They are left
	// out.
	ArmsBeside    bool     `json:"armsBeside"`
	ContrastAgent *bool    `json:"contrastAgent"`
	OutlineCut    bool     `json:"outlineCut"`
	Warnings      []string `json:"warnings"`
	// ReducedResolution is set by who reduced the series, nil for all its voxels.
	ReducedResolution *segment.Reduction `json:"reducedResolution,omitempty"`
	Options           Options            `json:"options"`
	// Classes hold the voxels of every class in the slice at the level, for
	// drawing. The keys are the Class constants.
	Classes map[string]*segment.Mask `json:"-"`

	stack stack
	spine *spine.Spine
	field [2]float64 // the width and depth of the scanned field in mm
}

// The keys of Body.Classes.
const (
	ClassSubcutaneous  = "subcutaneousFat"
	ClassVisceral      = "visceralFat"
	ClassIntermuscular = "intermuscularFat"
	ClassMuscle        = "muscle"
	ClassBone          = "bone"
	// ClassOther are organs, bowel, vessels and skin.
	ClassOther = "other"
)

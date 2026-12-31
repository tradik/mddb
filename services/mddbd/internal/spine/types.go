package spine

import "mddb/internal/segment"

// Place is a point in the series, in index coordinates and in the patient.
type Place struct {
	Voxel segment.Point `json:"voxel"`
	// Mm is x to the left, y to the back and z to the head.
	Mm Vec `json:"mm"`
}

// Range holds the indices Start ≤ i < End.
type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Box is a part of the series.
type Box struct {
	Slices  Range `json:"slices"`
	Rows    Range `json:"rows"`
	Columns Range `json:"columns"`
}

// Spine is what Analyse measured. Lists run from the head to the feet.
type Spine struct {
	// LabelsCertain says that the labels are anatomical names, counted from
	// LabelBasis. Otherwise they are "level 1" and so on from the top of the
	// scan.
	LabelsCertain bool   `json:"labelsCertain"`
	LabelBasis    string `json:"labelBasis"`
	// Confidence, 0 to 1, says how clearly the endplates show, not how likely a
	// marked level is altered.
	Confidence float64  `json:"confidence"`
	Warnings   []string `json:"warnings"`
	// ReducedResolution is set by who reduced the series, nil for all its voxels.
	ReducedResolution *segment.Reduction `json:"reducedResolution,omitempty"`
	// SoftTissueHu and BoneHu are the values of this scan the search went by.
	SoftTissueHu float64 `json:"softTissueHu"`
	BoneHu       float64 `json:"boneHu"`
	// SliceMm is the resolution along the column: the distance or the thickness
	// of the slices, whichever is larger.
	SliceMm float64 `json:"sliceMm"`
	// Centreline runs through the middle of the vertebral bodies.
	Centreline     []Place     `json:"centreline"`
	Vertebrae      []Vertebra  `json:"vertebrae"`
	Discs          []Disc      `json:"discs"`
	Alignments     []Alignment `json:"alignments"`
	Curvatures     []Curvature `json:"curvatures"`
	LevelsToReview []Review    `json:"levelsToReview"`
	// Options are those used, with the defaults filled in.
	Options Options `json:"options"`
}

// The values of Spine.LabelBasis.
const (
	BasisNone          = "none"
	BasisRibs          = "ribs"
	BasisSacrum        = "sacrum"
	BasisRibsAndSacrum = "ribsAndSacrum"
	// BasisConflict: ribs and sacrum would give different names.
	BasisConflict = "conflict"
)

// Heights are distances between two endplates in mm, near the front edge, in
// the middle and near the back edge.
type Heights struct {
	AnteriorMm  float64 `json:"anteriorMm"`
	MiddleMm    float64 `json:"middleMm"`
	PosteriorMm float64 `json:"posteriorMm"`
}

func (h Heights) mean() float64 { return (h.AnteriorMm + h.MiddleMm + h.PosteriorMm) / 3 }

// Endplate is the plane through the surface of a vertebral body to a disc.
type Endplate struct {
	Centre Place `json:"centre"`
	// Normal has length 1 and points to the head.
	Normal Vec `json:"normal"`
	// Front, Back, Left and Right are where the plane meets the outline of the
	// body, for drawing it.
	Front Place `json:"front"`
	Back  Place `json:"back"`
	Left  Place `json:"left"`
	Right Place `json:"right"`
	// SagittalDegrees is above 0 when the plane falls to the back, and
	// CoronalDegrees when it falls to the left.
	SagittalDegrees float64 `json:"sagittalDegrees"`
	CoronalDegrees  float64 `json:"coronalDegrees"`
}

// Rim is bone outside the expected outline of a vertebral body at an endplate.
type Rim struct {
	VolumeMl float64 `json:"volumeMl"`
	// ExtentMm is how far it reaches beyond the expected outline.
	ExtentMm float64 `json:"extentMm"`
	// Tip is the farthest place, nil when there is no outgrowth.
	Tip *Place `json:"tip,omitempty"`
}

// Vertebra describes one vertebral body, without its arch and processes.
type Vertebra struct {
	// Level counts the complete vertebral bodies from the top of the scan.
	Level   int     `json:"level"`
	Label   string  `json:"label"`
	Centre  Place   `json:"centre"`
	Box     Box     `json:"box"`
	Heights Heights `json:"heights"`
	// WedgeRatio is the anterior height by the posterior one, BiconcavityRatio
	// the middle height by the mean of those two, HeightRatio the mean height by
	// that of the adjacent bodies.
	WedgeRatio       float64 `json:"wedgeRatio"`
	BiconcavityRatio float64 `json:"biconcavityRatio"`
	HeightRatio      float64 `json:"heightRatio"`
	// DepthMm is the size from front to back halfway up, WidthMm that from side
	// to side.
	DepthMm       float64  `json:"depthMm"`
	WidthMm       float64  `json:"widthMm"`
	VolumeMl      float64  `json:"volumeMl"`
	UpperEndplate Endplate `json:"upperEndplate"`
	LowerEndplate Endplate `json:"lowerEndplate"`
	// TrabecularHu is the mean density inside, away from the cortex, nil for a
	// body too flat to have such a part.
	TrabecularHu *float64 `json:"trabecularHu"`
	// CanalMm is the depth of the spinal canal from front to back at its
	// narrowest behind this body, nil when its back wall does not show.
	CanalMm  *float64 `json:"canalMm"`
	UpperRim Rim      `json:"upperRim"`
	LowerRim Rim      `json:"lowerRim"`
	// Metal: there is metal close to this level, so its numbers are not
	// compared.
	Metal      bool    `json:"metal"`
	Confidence float64 `json:"confidence"`
	// Mask holds the voxels of the body.
	Mask *segment.Mask `json:"-"`
}

// Disc describes the space between two vertebral bodies.
type Disc struct {
	// UpperLevel and LowerLevel are the levels beside it. 0 is the vertebra
	// above level 1, and the last level plus 1 the one below it; the scan shows
	// those in part.
	UpperLevel int    `json:"upperLevel"`
	LowerLevel int    `json:"lowerLevel"`
	Label      string `json:"label"`
	Centre     Place  `json:"centre"`
	// Normal has length 1 and points to the head.
	Normal  Vec     `json:"normal"`
	Box     Box     `json:"box"`
	Heights Heights `json:"heights"`
	// HeightRatio is the mean height by that of the adjacent disc spaces.
	HeightRatio float64 `json:"heightRatio"`
	// WedgeDegrees is the angle between the endplates seen from the side, above
	// 0 when the space opens to the front.
	WedgeDegrees float64 `json:"wedgeDegrees"`
	MeanHu       float64 `json:"meanHu"`
	GasMl        float64 `json:"gasMl"`
	// CalciumMl is nil when the slices are more than 1.5 mm apart: the endplates
	// then reach into the slices of the disc.
	CalciumMl  *float64 `json:"calciumMl"`
	Confidence float64  `json:"confidence"`
}

package bowel

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

// Value is a measurement with its error.
type Value = measured.Value

// Bowel is the result of Analyse. Every entry is a suggestion for a clinician to
// look at or a measurement, no diagnosis.
type Bowel struct {
	PlacesToReview []PlaceToReview `json:"placesToReview"`
	// Contents are the volumes in the whole abdomen and in its parts.
	Contents Contents         `json:"contents"`
	Regions  []RegionContents `json:"regions"`
	// Segments are the parts of the bowel that could be followed, the longest path
	// of each connected lumen first.
	Segments []Segment `json:"segments"`
	// Widest is the largest calibre of every class that was found.
	Widest []Widest `json:"widest"`
	Levels []Level  `json:"levels"`
	// GasOutsideBowel are pockets without a bowel wall around them.
	GasOutsideBowel   []GasPocket `json:"gasOutsideBowel"`
	GasOutsideBowelMl Value       `json:"gasOutsideBowelMl"`
	// GasUnclear are pockets without a visible wall and with the round form of a
	// loop. The wall of a distended loop is often too thin to be seen.
	GasUnclear    []GasPocket    `json:"gasUnclear"`
	Outpouchings  []Outpouching  `json:"outpouchings"`
	PouchesByArea []PouchesCount `json:"outpouchingsByQuadrant"`
	// OutpouchingsAssessed is the part of the length of large-bowel-like segments
	// that holds enough gas to look for outpouchings.
	OutpouchingsAssessed float64  `json:"outpouchingsAssessed"`
	Fat                  Fat      `json:"fat"`
	Coverage             Coverage `json:"coverage"`
	// StomaLike are taken from the result of package wall, as information.
	StomaLike []Place `json:"stomaLike"`
	Divide    Divide  `json:"divide"`
	// Landmarks are what Compare lays two results on each other by.
	Landmarks []Landmark `json:"landmarks"`
	// Gravity is the direction in which fluid collects, in the axes of the patient.
	Gravity      Vec    `json:"gravity"`
	GravityBasis string `json:"gravityBasis"`
	// FatHu and SoftTissueHu are the values of this scan the search went by.
	FatHu        float64 `json:"fatHu"`
	SoftTissueHu float64 `json:"softTissueHu"`
	SliceMm      float64 `json:"sliceMm"`
	// FromZMm and ToZMm enclose the part of the abdomen that was looked at.
	FromZMm  float64  `json:"fromZMm"`
	ToZMm    float64  `json:"toZMm"`
	Warnings []string `json:"warnings"`
	// ReducedResolution is set by who reduced the series, nil for all its voxels.
	ReducedResolution *segment.Reduction `json:"reducedResolution,omitempty"`
	Limits            []string           `json:"limits"`
	Options           Options            `json:"options"`

	cells *cellSets
}

// Contents are volumes of what lies in the lumen, by density.
type Contents struct {
	GasMl Value `json:"gasMl"`
	// FluidMl is the fluid below gas-fluid levels. Fluid in loops without gas looks
	// like any soft tissue and is not counted.
	FluidMl Value `json:"fluidMl"`
	// DenseMl is stool, known by the bubbles in it, and contrast agent.
	DenseMl    Value `json:"denseMl"`
	StoolMl    Value `json:"stoolMl"`
	ContrastMl Value `json:"contrastMl"`
}

// RegionContents are the contents of a part of the abdomen.
type RegionContents struct {
	Region string `json:"region"`
	Contents
}

// Station is a cross-section on the middle line of a segment.
type Station struct {
	Place Place `json:"place"`
	// AlongMm is the way from the start of the segment.
	AlongMm float64 `json:"alongMm"`
	// CalibreMm is the diameter of a circle with the area of the lumen.
	CalibreMm Value `json:"calibreMm"`
	// WidestMm and NarrowestMm are the largest and smallest extents of the lumen.
	WidestMm    float64 `json:"widestMm"`
	NarrowestMm float64 `json:"narrowestMm"`
	// WholeLumen is false at the ends of a segment and where the lumen goes on to
	// the side. Such sections are not used for the measurements.
	WholeLumen bool `json:"wholeLumen"`
	// WallMm is nil where the wall cannot be measured.
	WallMm *float64 `json:"wallMm"`
}

// Segment is a part of the bowel whose lumen could be followed.
type Segment struct {
	ID int `json:"id"`
	// Lumen is the same for segments whose lumen hangs together.
	Lumen int    `json:"lumen"`
	Class string `json:"class"`
	// ClassBasis says what the class rests on.
	ClassBasis []string `json:"classBasis"`
	// CaecumRegion: a large-bowel-like segment that reaches into the lower right.
	CaecumRegion bool   `json:"caecumRegion"`
	Quadrant     string `json:"quadrant"`
	Centre       Place  `json:"centre"`
	Box          Box    `json:"box"`
	LengthMm     Value  `json:"lengthMm"`
	VolumeMl     Value  `json:"volumeMl"`
	// MedianCalibreMm and MaxCalibreMm are nil when no section shows the whole
	// lumen.
	MedianCalibreMm *Value `json:"medianCalibreMm"`
	MaxCalibreMm    *Value `json:"maxCalibreMm"`
	MaxCalibreAt    *Place `json:"maxCalibreAt"`
	Wall            Wall   `json:"wall"`
	// FatHu is the mean density of the fat around the stretch with the densest
	// fat, nil where there is too little fat.
	FatHu        *Value `json:"fatHu"`
	Outpouchings int    `json:"outpouchings"`
	// Centreline has a station about every 5 mm.
	Centreline []Station `json:"centreline"`
}

// Wall is the thickness of the wall of a segment.
type Wall struct {
	// ThicknessMm is the median over the sections where it can be measured, nil
	// without any.
	ThicknessMm *Value `json:"thicknessMm"`
	// Reason says why there is no thickness.
	Reason string `json:"reason,omitempty"`
	// MeasuredShare is the part of the sections where it was measured.
	MeasuredShare float64 `json:"measuredShare"`
}

// Widest is the largest calibre of a class.
type Widest struct {
	Class     string `json:"class"`
	Segment   int    `json:"segment"`
	CalibreMm Value  `json:"calibreMm"`
	Place     Place  `json:"place"`
	Quadrant  string `json:"quadrant"`
}

// Level is a horizontal border between gas and fluid.
type Level struct {
	Centre  Place `json:"centre"`
	WidthMm Value `json:"widthMm"`
	AreaCm2 Value `json:"areaCm2"`
	// FluidMl is the fluid below it.
	FluidMl  Value  `json:"fluidMl"`
	Quadrant string `json:"quadrant"`
	// Segment is 0 when the lumen was too small to be followed.
	Segment int    `json:"segment"`
	Class   string `json:"class"`
}

// GasPocket is gas that is not known to lie in bowel.
type GasPocket struct {
	Location string  `json:"location,omitempty"`
	Quadrant string  `json:"quadrant"`
	VolumeMl Value   `json:"volumeMl"`
	LongMm   float64 `json:"longMm"`
	ThickMm  float64 `json:"thickMm"`
	Centre   Place   `json:"centre"`
	Box      Box     `json:"box"`
	Reason   string  `json:"reason"`
}

// Outpouching is a small bulge on the outer side of a large-bowel-like segment.
type Outpouching struct {
	Segment  int    `json:"segment"`
	Quadrant string `json:"quadrant"`
	SizeMm   Value  `json:"sizeMm"`
	VolumeMl Value  `json:"volumeMl"`
	// DenseContent: it holds something denser than soft tissue.
	DenseContent bool  `json:"denseContent"`
	Centre       Place `json:"centre"`
	Box          Box   `json:"box"`
}

// PouchesCount is the number of outpouchings in a quadrant.
type PouchesCount struct {
	Quadrant string `json:"quadrant"`
	Count    Value  `json:"count"`
}

// Fat is the fat of the abdomen far from the bowel that was found.
type Fat struct {
	// ReferenceHu is nil when there is too little of it.
	ReferenceHu *Value `json:"referenceHu"`
}

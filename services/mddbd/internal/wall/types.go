package wall

import (
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/stats"
)

// Series, Place, Box, Range and Vec are those of package spine, so that one
// series and one viewer serve both.
type (
	Series = spine.Series
	Place  = spine.Place
	Box    = spine.Box
	Range  = spine.Range
	Vec    = spine.Vec
)

// Value is a measurement with its error.
type Value struct {
	Value       float64            `json:"value"`
	Unit        string             `json:"unit"`
	Uncertainty *stats.Uncertainty `json:"uncertainty"`
}

// Umbilicus is where the skin comes closest to the layer in the midline.
type Umbilicus struct {
	Centre Place `json:"centre"`
	// DepthMm is the way from the layer to the skin.
	DepthMm float64 `json:"depthMm"`
	// Certain: every check passed. A place measured from a doubtful umbilicus is
	// doubtful, too.
	Certain bool `json:"certain"`
	// Reason says why it is doubtful, when the way the patient lay explains it.
	Reason string `json:"reason,omitempty"`
	// Confidence, 0 to 1, is the share of the checks that passed, no probability.
	Confidence float64 `json:"confidence"`
	Checks     []Check `json:"checks"`
}

// MidlinePoint is the distance between the rectus muscles at one height.
type MidlinePoint struct {
	ZMm   float64 `json:"zMm"`
	Level string  `json:"level,omitempty"`
	// WidthMm is nil where an edge does not show.
	WidthMm *float64 `json:"widthMm"`
	// PlusMinusMm is the error of WidthMm, nil without it.
	PlusMinusMm *float64 `json:"plusMinusMm"`
}

// Midline describes the distance between the rectus muscles.
type Midline struct {
	Assessable bool   `json:"assessable"`
	Reason     string `json:"reason,omitempty"`
	// Widest is the largest distance, as the median over 20 mm of height, at WidestAt.
	Widest   *Value `json:"widest"`
	WidestAt *Place `json:"widestAt"`
	// WidestLocation says where that is in the patient.
	WidestLocation *MidlineLocation `json:"widestLocation"`
	MedianWidthMm  *float64         `json:"medianWidthMm"`
	// AboveReference are the heights over which the distance is larger than
	// Options.MidlineReferenceMm, from the head to the feet.
	AboveReference []MidlineSegment `json:"aboveReference"`
	// StandardPlaces are the distances at the umbilicus and at fixed distances from
	// it, from the head to the feet.
	StandardPlaces []StandardPlace `json:"standardPlaces"`
	Profile        []MidlinePoint  `json:"profile"`
}

// GroinSide is what lies in front of the pubic bone on one side.
type GroinSide struct {
	// AreaCm2 and CalibreMm are those of the largest structure in the fat in
	// front of the bone; the normal cord counts, too. They are nil when none shows
	// or it cannot be measured, and Reason says why.
	AreaCm2   *float64 `json:"areaCm2"`
	CalibreMm *Value   `json:"calibreMm"`
	Reason    string   `json:"reason,omitempty"`
	// VolumeMl is the volume of all such structures over the heights looked at.
	VolumeMl Value   `json:"volumeMl"`
	GasMl    float64 `json:"gasMl"`
}

// Groin compares the groins.
type Groin struct {
	Assessable bool       `json:"assessable"`
	Reason     string     `json:"reason,omitempty"`
	Left       *GroinSide `json:"left"`
	Right      *GroinSide `json:"right"`
	// AsymmetryMl is the volume on the left less that on the right.
	AsymmetryMl *Value `json:"asymmetryMl"`
}

// Hiatus describes the space behind the heart above the opening of the
// diaphragm for the oesophagus.
type Hiatus struct {
	Assessable bool   `json:"assessable"`
	Reason     string `json:"reason,omitempty"`
	// Level is the lowest height with lung on both sides in front of the column.
	Level *Place `json:"level"`
	// AboveMm is how far gas or fat of more than the normal size reaches above
	// Level.
	AboveMm *Value `json:"aboveMm"`
	// WidthMm is the width of that at the level, nil when it cannot be traced.
	WidthMm *Value `json:"widthMm"`
}

// Arc is a part of the ring that was not looked at.
type Arc struct {
	FromClock float64 `json:"fromClock"`
	ToClock   float64 `json:"toClock"`
	FromZMm   float64 `json:"fromZMm"`
	ToZMm     float64 `json:"toZMm"`
	Reason    string  `json:"reason"`
}

// Ring is the outer contour of the muscle and fascia layer at one height.
type Ring struct {
	ZMm float64 `json:"zMm"`
	// Slice is the slice that holds the whole ring, nil in a series whose slices
	// cut through it; Wall.ContourSliceReason says so.
	Slice  *int            `json:"slice"`
	Points []segment.Point `json:"points"`
	// Seen says for every point whether the layer shows there. Elsewhere the
	// contour is drawn between its neighbours.
	Seen []bool `json:"seen"`
}

// Level is the height of a vertebra.
type Level struct {
	Label string  `json:"label"`
	ZMm   float64 `json:"zMm"`
}

// Wall is the result of Analyse.
type Wall struct {
	PlacesToReview []PlaceToReview `json:"placesToReview"`
	UnclearPlaces  []UnclearPlace  `json:"unclearPlaces"`
	// StomaLike are places where contents of the abdomen with gas reach the skin
	// through the layer.
	StomaLike []Place    `json:"stomaLike"`
	Umbilicus *Umbilicus `json:"umbilicus"`
	// UmbilicusReason and XiphoidReason say why a landmark is missing.
	UmbilicusReason string `json:"umbilicusReason,omitempty"`
	// Xiphoid is the lower end of the sternum.
	Xiphoid       *Xiphoid `json:"xiphoid"`
	XiphoidReason string   `json:"xiphoidReason,omitempty"`
	Midline       Midline  `json:"midline"`
	Groin         Groin    `json:"groin"`
	Hiatus        Hiatus   `json:"hiatus"`
	// AssessedShare is the part of the front and the sides of the abdomen, over
	// the heights FromZMm to ToZMm, that was looked at. NotAssessed lists the rest.
	AssessedShare float64 `json:"assessedShare"`
	FromZMm       float64 `json:"fromZMm"`
	ToZMm         float64 `json:"toZMm"`
	NotAssessed   []Arc   `json:"notAssessed"`
	// SubcutaneousMm is the median thickness of the fat over the layer.
	SubcutaneousMm float64 `json:"subcutaneousMm"`
	Contour        []Ring  `json:"contour"`
	// ContourSliceReason says why rings have no slice.
	ContourSliceReason string  `json:"contourSliceReason,omitempty"`
	Levels             []Level `json:"levels"`
	// FatHu and MuscleHu are the values of this scan the search went by.
	FatHu    float64  `json:"fatHu"`
	MuscleHu float64  `json:"muscleHu"`
	SliceMm  float64  `json:"sliceMm"`
	Warnings []string `json:"warnings"`
	// ReducedResolution is set by who reduced the series, nil for all its voxels.
	ReducedResolution *segment.Reduction `json:"reducedResolution,omitempty"`
	Limits            []string           `json:"limits"`
	Options           Options            `json:"options"`
}

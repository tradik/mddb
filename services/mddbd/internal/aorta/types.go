package aorta

import "mddb/internal/segment"

// Aorta is what Analyse measured. Lists run downstream: from the heart, or the
// upper end of the scan, to the feet.
type Aorta struct {
	// Contrast: the blood holds contrast agent.
	Contrast bool `json:"contrast"`
	// SliceMm is the distance or the thickness of the slices, whichever is larger.
	SliceMm float64 `json:"sliceMm"`
	// LumenHu is the usual value of the blood, SoftTissueHu that of the soft
	// tissue of this scan, NoiseHu the standard deviation of voxels in the blood.
	LumenHu      float64 `json:"lumenHu"`
	SoftTissueHu float64 `json:"softTissueHu"`
	NoiseHu      float64 `json:"noiseHu"`
	// LumenUncertainty covers the noise, not the calibration of the scanner.
	LumenUncertainty Uncertainty `json:"lumenUncertainty"`
	// Confidence is the part of the outer wall, over the whole length, on which an
	// edge shows: 1 when all of it does. It is not a probability, neither of the
	// measurements being right nor of a marked place being altered.
	Confidence float64  `json:"confidence"`
	Warnings   []string `json:"warnings"`
	// ReducedResolution is set by who reduced the series, nil for all its voxels.
	ReducedResolution *segment.Reduction `json:"reducedResolution,omitempty"`
	// ZonesCertain says that the zones come from named vertebrae. ZoneBasis
	// tells what they come from.
	ZonesCertain bool   `json:"zonesCertain"`
	ZoneBasis    string `json:"zoneBasis"`

	Stations    []Station    `json:"stations"`
	Bifurcation *Bifurcation `json:"bifurcation"`
	Summary     Summary      `json:"summary"`
	Calcium     Calcium      `json:"calcium"`
	// PlacesToReview are the measurements beyond the thresholds.
	PlacesToReview []Review `json:"placesToReview"`
	// Options are those used, with the defaults filled in.
	Options Options `json:"options"`

	// Mask holds the voxels up to the outer wall, CalciumMask those of calcium in
	// the wall.
	Mask        *segment.Mask `json:"-"`
	CalciumMask *segment.Mask `json:"-"`
}

// The values of Aorta.ZoneBasis.
const (
	BasisVertebrae           = "vertebrae"
	BasisLungs               = "lungs"
	BasisBifurcation         = "bifurcation"
	BasisLungsAndBifurcation = "lungsAndBifurcation"
	BasisNone                = "none"
)

// Zone is a part of the aorta.
type Zone string

// The values of Station.Zone.
const (
	// ZoneArch is the ascending aorta and the arch.
	ZoneArch Zone = "ascendingOrArch"
	// ZoneThoracic is the descending aorta above the diaphragm.
	ZoneThoracic Zone = "thoracic"
	// ZoneAboveRenal and ZoneBelowRenal are the abdominal aorta above and below
	// the usual level of the renal arteries.
	ZoneAboveRenal Zone = "abdominalAboveRenal"
	ZoneBelowRenal Zone = "abdominalBelowRenal"
	// ZoneAbdominal is an abdominal part whose place relative to the renal
	// arteries is not known.
	ZoneAbdominal Zone = "abdominal"
	ZoneUnknown   Zone = "unknown"
)

// thoracic tells which limit of the diameter holds. An unknown zone has no lung
// beside it and is taken as abdominal.
func (z Zone) thoracic() bool { return z == ZoneThoracic || z == ZoneArch }

// Diameters are those of the outer wall in a cross-section at right angles to
// the centreline.
type Diameters struct {
	// MaxMm and MinMm are the largest and the smallest distance of two parallel
	// lines that enclose the outline.
	MaxMm float64 `json:"maxMm"`
	MinMm float64 `json:"minMm"`
	// EquivalentMm is the diameter of the circle with the same area.
	EquivalentMm float64 `json:"equivalentMm"`
	AreaMm2      float64 `json:"areaMm2"`
	// DiameterUncertainty is that of each of the three diameters.
	DiameterUncertainty Uncertainty `json:"diameterUncertainty"`
	AreaUncertainty     Uncertainty `json:"areaUncertainty"`
	// Roundness is MinMm by MaxMm.
	Roundness float64 `json:"roundness"`
	// BoundaryClear: the wall shows on most of the circumference, ClearShare is
	// the part. An outline that is not clear is an estimate from the edges that
	// show and from the vessel above and below.
	BoundaryClear bool    `json:"boundaryClear"`
	ClearShare    float64 `json:"clearShare"`
	// UpperLimitMm is the equivalent diameter with all soft tissue the scan does
	// not part from the vessel, nil where nothing was left out.
	UpperLimitMm *float64 `json:"upperLimitMm"`
	// Outline has the corners of the outer wall in mm in the patient, for drawing
	// it.
	Outline []Vec `json:"outline"`
}

// Station is a cross-section, every 5 mm along the centreline.
type Station struct {
	Index int `json:"index"`
	// DistanceMm is the length of the centreline from the first station.
	DistanceMm float64 `json:"distanceMm"`
	Centre     Place   `json:"centre"`
	// Direction has length 1 and points downstream.
	Direction Vec `json:"direction"`
	// DirectionErrorDegrees is by how much it may be off.
	DirectionErrorDegrees float64 `json:"directionErrorDegrees"`
	Zone                  Zone    `json:"zone"`
	// Level is the vertebra at the same height, empty without named vertebrae.
	Level string `json:"level"`
	Diameters
	LumenHu          float64     `json:"lumenHu"`
	LumenUncertainty Uncertainty `json:"lumenUncertainty"`
	// ReferenceMm is the equivalent diameter of the adjacent vessel and
	// WideningRatio that of this station by it; nil where too little of the
	// vessel beside it shows clearly.
	ReferenceMm         *float64     `json:"referenceMm"`
	WideningRatio       *float64     `json:"wideningRatio"`
	WideningUncertainty *Uncertainty `json:"wideningUncertainty"`
	// CalciumMm3 is the calcium in the wall up to halfway to the next stations,
	// CalciumShare the part of the circumference that has some.
	CalciumMm3              float64     `json:"calciumMm3"`
	CalciumUncertainty      Uncertainty `json:"calciumUncertainty"`
	CalciumShare            float64     `json:"calciumShare"`
	CalciumShareUncertainty Uncertainty `json:"calciumShareUncertainty"`
	// CalciumHidden is the part of the circumference where bone or another vessel
	// touches the wall and calcium is not counted.
	CalciumHidden float64 `json:"calciumHidden"`
	// LumenMm2 is the area of the blood, nil without contrast agent.
	LumenMm2            *float64     `json:"lumenMm2"`
	LumenMm2Uncertainty *Uncertainty `json:"lumenMm2Uncertainty"`
	// Layer, SecondChannel, DenseLayer and Gas are nil where there is none.
	Layer         *Layer   `json:"layer"`
	SecondChannel *Channel `json:"secondChannel"`
	DenseLayer    *Dense   `json:"denseLayer"`
	Gas           *Gas     `json:"gas"`
	Metal         bool     `json:"metal"`
}

// Layer is what does not take up contrast agent between the blood and the outer
// wall, where it is thicker than Options.MinLayerMm.
type Layer struct {
	// It includes the wall itself.
	ThicknessMm float64     `json:"thicknessMm"`
	Uncertainty Uncertainty `json:"uncertainty"`
	// Share is the part of the circumference with it, in one piece.
	Share  float64 `json:"share"`
	Centre Place   `json:"centre"`
}

// Channel is the smaller of two parts of the blood with a thin line between them.
type Channel struct {
	AreaMm2         float64     `json:"areaMm2"`
	AreaUncertainty Uncertainty `json:"areaUncertainty"`
	MeanHu          float64     `json:"meanHu"`
	MeanUncertainty Uncertainty `json:"meanUncertainty"`
	Centre          Place       `json:"centre"`
}

// Dense is a part of the wall that is denser than the blood in a scan without
// contrast agent.
type Dense struct {
	// ExcessHu is how much denser it is.
	ExcessHu    float64     `json:"excessHu"`
	Uncertainty Uncertainty `json:"uncertainty"`
	Share       float64     `json:"share"`
	Centre      Place       `json:"centre"`
}

// Gas is a small spot of gas in the vessel or at its wall.
type Gas struct {
	AreaMm2     float64     `json:"areaMm2"`
	Uncertainty Uncertainty `json:"uncertainty"`
	Centre      Place       `json:"centre"`
}

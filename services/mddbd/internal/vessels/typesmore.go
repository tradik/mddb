package vessels

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

// The states of the contrast agent.
const (
	StateNone     = "none"
	StateArterial = "arterial"
	StateVenous   = "venous"
	StateDelayed  = "delayed"
	StateMixed    = "mixed"
)

// Contrast is where the contrast agent was at the time of the scan. Everything
// else depends on it.
type Contrast struct {
	State string `json:"state"`
	// Statement says it in words with the values it comes from.
	Statement string `json:"statement"`
	// AortaHu, VenaCavaHu and PortalHu are the density of the blood, nil where the
	// vessel does not show. PortalHu is that of the largest vessel in front of the
	// vena cava.
	AortaHu      Value         `json:"aortaHu"`
	VenaCavaHu   *Value        `json:"venaCavaHu"`
	PortalHu     *Value        `json:"portalHu"`
	SoftTissueHu float64       `json:"softTissueHu"`
	Kidneys      []KidneyPhase `json:"kidneys"`
	// UrinaryContrast: the collecting system of a kidney holds contrast agent.
	UrinaryContrast bool `json:"urinaryContrast"`
	// VeinToArtery is the enhancement of the vena cava by that of the aorta, nil
	// without either.
	VeinToArtery *float64 `json:"veinToArtery"`
}

// KidneyPhase is the density of the layers of a kidney.
type KidneyPhase struct {
	Side      string `json:"side"`
	CortexHu  Value  `json:"cortexHu"`
	MedullaHu Value  `json:"medullaHu"`
	// CollectingHu is the density of the densest part inside the kidney.
	CollectingHu float64 `json:"collectingHu"`
}

// VenaCava is the inferior vena cava, cut across the patient.
type VenaCava struct {
	// BoundaryClear: an edge shows on most of the circumference. Otherwise the
	// outline is an approximation from the edges that show.
	BoundaryClear bool    `json:"boundaryClear"`
	ClearShare    float64 `json:"clearShare"`
	// Approximate: without contrast agent in it, only fat beside it shows where it
	// ends.
	Approximate bool          `json:"approximate"`
	Stations    []CavaStation `json:"stations"`

	Mask *segment.Mask `json:"-"`
}

// CavaStation is a cross-section of the vena cava.
type CavaStation struct {
	Centre        Place   `json:"centre"`
	RadiusMm      float64 `json:"radiusMm"`
	EquivalentMm  Value   `json:"equivalentMm"`
	Hu            float64 `json:"hu"`
	BoundaryClear bool    `json:"boundaryClear"`
}

// Vessel is a named vessel, or a course without a name, over all its segments.
type Vessel struct {
	Name     string `json:"name"`
	Basis    string `json:"basis"`
	Segments []int  `json:"segments"`
	LengthMm Value  `json:"lengthMm"`
	// OriginMm is the usual equivalent diameter from 3 to 12 mm behind the origin,
	// TypicalMm that of the whole vessel; nil when no station there counts.
	OriginMm  *Value `json:"originMm"`
	TypicalMm *Value `json:"typicalMm"`
	// Narrowest is where the diameter falls most below that of the vessel before
	// and behind, whether it is marked or not; nil when nothing could be compared.
	Narrowest *Narrowing `json:"narrowest"`
	// Widest is where it lies most above.
	Widest     *Widening `json:"widest"`
	CalciumMm3 Value     `json:"calciumMm3"`
	// OriginCalciumShare is the largest part of the circumference with calcium
	// within 10 mm of the origin.
	OriginCalciumShare float64 `json:"originCalciumShare"`
}

// Narrowing compares a cross-section with the vessel before and behind.
type Narrowing struct {
	Segment    int     `json:"segment"`
	Station    int     `json:"station"`
	DistanceMm float64 `json:"distanceMm"`
	LengthMm   float64 `json:"lengthMm"`
	DiameterMm Value   `json:"diameterMm"`
	// ReferenceMm is the usual diameter of the vessel within 30 mm before and
	// behind, taken to this place on a straight line, so that a vessel that tapers
	// is not narrowed.
	ReferenceMm     Value `json:"referenceMm"`
	DiameterPercent Value `json:"diameterPercent"`
	AreaPercent     Value `json:"areaPercent"`
	// BothSides: there is vessel to compare with before and behind.
	BothSides bool `json:"bothSides"`
}

// Widening compares a cross-section with the vessel before and behind.
type Widening struct {
	Segment     int     `json:"segment"`
	Station     int     `json:"station"`
	DistanceMm  float64 `json:"distanceMm"`
	LengthMm    float64 `json:"lengthMm"`
	DiameterMm  Value   `json:"diameterMm"`
	ReferenceMm Value   `json:"referenceMm"`
	Ratio       Value   `json:"ratio"`
}

// Pair compares a vessel of the left side with that of the right one.
type Pair struct {
	Name    string `json:"name"`
	LeftMm  Value  `json:"leftMm"`
	RightMm Value  `json:"rightMm"`
	// Difference is left less right.
	Difference measured.Change `json:"difference"`
}

// Coverage is how far a system was followed.
type Coverage struct {
	Statement string `json:"statement"`
	// LengthMm is that of all centrelines without the trunk, FarthestMm the
	// longest way from the trunk to an end.
	LengthMm   float64 `json:"lengthMm"`
	FarthestMm float64 `json:"farthestMm"`
	// SmallestMm is the smallest diameter that was reached.
	SmallestMm  float64      `json:"smallestMm"`
	Generations []Generation `json:"generations"`
	// Ends counts the segments by the way they end.
	Ends map[string]int `json:"ends"`
	// Rejected are courses that were left out because their cross-sections are not
	// those of a tube.
	Rejected int `json:"rejected"`
	// Truncated: there were more courses than are followed.
	Truncated bool `json:"truncated"`
	// Unresolved are places where a vessel that is measured before and behind
	// becomes thinner than SmallestCalibreMm. Whether it is narrowed there cannot
	// be measured in this scan.
	Unresolved []Unresolved `json:"unresolved"`
}

// Generation sums up the segments with the same number of branches before them.
type Generation struct {
	Generation int     `json:"generation"`
	Segments   int     `json:"segments"`
	LengthMm   float64 `json:"lengthMm"`
	SmallestMm float64 `json:"smallestMm"`
}

// Unresolved is a place that is too thin to be measured.
type Unresolved struct {
	Segment   int     `json:"segment"`
	Name      string  `json:"name"`
	Centre    Place   `json:"centre"`
	LengthMm  float64 `json:"lengthMm"`
	Statement string  `json:"statement"`
}

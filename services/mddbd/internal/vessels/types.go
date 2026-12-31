package vessels

import (
	"mddb/internal/aorta"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// The types of a series and of places are those of package spine.
type (
	Series = spine.Series
	Place  = spine.Place
	Box    = spine.Box
	Vec    = spine.Vec
)

// Value is a measurement with its error.
type Value = measured.Value

// Input is a series with what is known about it.
type Input struct {
	Series Series
	// Aorta is the result of package aorta for the same series, with its masks.
	// Without it Analyse measures the aorta itself.
	Aorta *aorta.Aorta
	// Spine is only handed on to package aorta when Aorta is nil.
	Spine *spine.Spine
	// Organs are masks of the same series. They give branches their names and part
	// organs with contrast agent from vessels. Each may be nil.
	Organs Organs
}

// Organs are masks of organs.
type Organs struct {
	LeftKidney, RightKidney, Liver, Spleen *segment.Mask
}

// Vessels is what Analyse found and measured.
type Vessels struct {
	Contrast Contrast `json:"contrast"`
	// TreeAvailable: branches of at least one system could be followed. TreeReason
	// is one of the Reason constants otherwise, and TreeStatement says it in words.
	TreeAvailable bool   `json:"treeAvailable"`
	TreeReason    string `json:"treeReason,omitempty"`
	TreeStatement string `json:"treeStatement"`
	// SmallestCalibreMm is the smallest diameter this scan can support: three
	// times the longest side of a voxel. Smaller ones are given with their error
	// and never mark a narrowing.
	SmallestCalibreMm float64 `json:"smallestCalibreMm"`
	// Systems are arterial, venous and portal, in this order, also those that do
	// not show.
	Systems []System `json:"systems"`
	// VenaCava is nil when it does not show.
	VenaCava *VenaCava `json:"venaCava"`
	Calcium  Calcium   `json:"calcium"`
	// Variants are facts about the number and origin of branches.
	Variants []string `json:"variants"`
	// Pairs compares the vessels of the two sides.
	Pairs []Pair `json:"pairs"`
	// PlacesToReview are the measurements beyond the thresholds. An empty list
	// does not say that the vessels are healthy: Systems[i].Coverage has what was
	// looked at.
	PlacesToReview []Review `json:"placesToReview"`
	Warnings       []string `json:"warnings"`
	Limits         []string `json:"limits"`
	// Options are those used, with the defaults filled in.
	Options Options `json:"options"`

	// CalciumMask holds the calcium in the walls of all vessels but the aorta,
	// which has its own in package aorta.
	CalciumMask *segment.Mask `json:"-"`
	// Aorta is the result everything starts from.
	Aorta *aorta.Aorta `json:"-"`
}

// The names of a system.
const (
	Arterial = "arterial"
	Venous   = "venous"
	Portal   = "portal"
)

// System is a tree of vessels.
type System struct {
	System string `json:"system"`
	// Available: its branches were followed. Without them Reason and Statement say
	// why, and Segments has at most the trunk.
	Available bool      `json:"available"`
	Reason    string    `json:"reason,omitempty"`
	Statement string    `json:"statement"`
	Nodes     []Node    `json:"nodes"`
	Segments  []Segment `json:"segments"`
	// Vessels are the segments with one name each, or one course without a name.
	Vessels  []Vessel `json:"vessels"`
	Coverage Coverage `json:"coverage"`
	// Mask holds the lumen of the branches, without the trunk of the arterial
	// system, which is in Aorta.Mask. It is nil without a tree.
	Mask *segment.Mask `json:"-"`
}

// The kinds of a node.
const (
	NodeOrigin = "origin"
	NodeBranch = "branch"
	NodeEnd    = "end"
)

// Node is where a vessel begins, divides or ends.
type Node struct {
	ID     int    `json:"id"`
	Kind   string `json:"kind"`
	Centre Place  `json:"centre"`
}

// Segment is a vessel between two nodes. Its stations run away from the trunk,
// in veins against the blood.
type Segment struct {
	ID int `json:"id"`
	// Parent is the segment it comes from, -1 for the trunk.
	Parent int `json:"parent"`
	From   int `json:"from"`
	To     int `json:"to"`
	// Generation is 0 for the trunk and one more behind every branch.
	Generation int    `json:"generation"`
	Name       string `json:"name"`
	// Basis is what the name comes from; for one without a name why it has none.
	Basis    string    `json:"basis"`
	LengthMm Value     `json:"lengthMm"`
	Stations []Station `json:"stations"`
	// LumenHu is the mean density of the blood.
	LumenHu    Value `json:"lumenHu"`
	CalciumMm3 Value `json:"calciumMm3"`
	// End is one of the End constants for a segment that ends, else empty.
	End string `json:"end,omitempty"`
	// GapMm is the length without contrast agent before it, 0 for none.
	GapMm float64 `json:"gapMm,omitempty"`
}

// The ways a segment ends.
const (
	// EndTapered: it became thinner than the scan resolves.
	EndTapered = "tapered"
	// EndLeftScan: it runs out of the scan or of the part that was looked at.
	EndLeftScan = "leftScan"
	// EndOrgan: it reaches a kidney, the liver or the spleen.
	EndOrgan = "reachedOrgan"
	// EndBone: it touches bone of the same density.
	EndBone = "lostInBone"
	// EndOther: it touches something else of the same or a higher density, such as
	// bowel, the urinary tract or an organ.
	EndOther = "lostInDense"
	// EndStop: the contrast agent stops at full calibre.
	EndStop = "contrastStop"
	// EndUnclear: none of these is certain.
	EndUnclear = "unclear"
)

// Station is a cross-section at right angles to a centreline.
type Station struct {
	DistanceMm float64 `json:"distanceMm"`
	Centre     Place   `json:"centre"`
	// RadiusMm is half of EquivalentMm, for drawing a tube.
	RadiusMm float64 `json:"radiusMm"`
	// MaxMm and MinMm are the largest and the smallest distance of two parallel
	// lines around the lumen, EquivalentMm the diameter of the circle with the
	// same area.
	MaxMm        Value   `json:"maxMm"`
	MinMm        Value   `json:"minMm"`
	EquivalentMm Value   `json:"equivalentMm"`
	LumenHu      float64 `json:"lumenHu"`
	CalciumMm3   float64 `json:"calciumMm3"`
	// CalciumShare is the part of the circumference with calcium.
	CalciumShare float64 `json:"calciumShare"`
	// ClearShare is the part of the circumference with an edge.
	ClearShare float64 `json:"clearShare"`
	// BelowResolution: the diameter is below SmallestCalibreMm.
	BelowResolution bool `json:"belowResolution,omitempty"`
	// Disturbed says why the station does not count for a comparison: a branch or
	// another vessel beside it, metal, or the moving heart. Empty when it does.
	Disturbed string `json:"disturbed,omitempty"`
}

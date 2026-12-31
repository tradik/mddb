package bowel

import "mddb/internal/bodycomp/measured"

// The values of Comparison.AlignedBy.
const (
	AlignedByVertebrae = "vertebrae"
	AlignedByUmbilicus = "umbilicus"
)

// The values of Status in a comparison.
const (
	StatusBoth       = "both"
	StatusOnlyBefore = "onlyBefore"
	StatusOnlyAfter  = "onlyAfter"
)

// Comparison is what changed from one series of a person to a later one.
type Comparison struct {
	AlignedBy string `json:"alignedBy"`
	// ShiftMm is added to the places of the earlier series.
	ShiftMm Vec `json:"shiftMm"`
	// Contents, Widest, Levels and GasOutsideBowelMl change from hour to hour.
	// They are given as numbers, and no place is marked for them.
	Contents          ContentsChange  `json:"contents"`
	Widest            []WidestChange  `json:"widest"`
	Levels            measured.Change `json:"levels"`
	GasOutsideBowelMl measured.Change `json:"gasOutsideBowelMl"`
	// Outpouchings and CalibreChanges last, so they are matched between the dates.
	Outpouchings   []PouchesChange `json:"outpouchings"`
	CalibreChanges []PlaceChange   `json:"calibreChanges"`
	Warnings       []string        `json:"warnings"`
	Limits         []string        `json:"limits"`
}

// ContentsChange holds the changes of the volumes in the lumen.
type ContentsChange struct {
	GasMl   measured.Change `json:"gasMl"`
	FluidMl measured.Change `json:"fluidMl"`
	DenseMl measured.Change `json:"denseMl"`
}

// WidestChange is the largest calibre of a class on both dates.
type WidestChange struct {
	Class  string `json:"class"`
	Status string `json:"status"`
	// CalibreMm is nil when the class was found on one date only.
	CalibreMm *measured.Change `json:"calibreMm"`
}

// PouchesChange is the number of outpouchings in a quadrant on both dates.
type PouchesChange struct {
	Quadrant string          `json:"quadrant"`
	Status   string          `json:"status"`
	Count    measured.Change `json:"count"`
}

// PlaceChange is a change of calibre that was suggested on one of the dates or
// on both.
type PlaceChange struct {
	Status string `json:"status"`
	// Before and After are the numbers of the place in PlacesToReview, nil on a
	// date without it.
	Before *int `json:"before"`
	After  *int `json:"after"`
	// ApartMm is the distance of the two after the shift, nil for one date.
	ApartMm *float64 `json:"apartMm"`
	// CalibreRatio is nil for a place of one date. That it is missing on the other
	// may be due to the content of the bowel or to the scan.
	CalibreRatio *measured.Change `json:"calibreRatio"`
}

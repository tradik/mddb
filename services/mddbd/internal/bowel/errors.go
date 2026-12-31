package bowel

import (
	"errors"

	"mddb/internal/bodycomp/trunk"
)

// The reasons of a refusal.
const (
	// ReasonNotCT: the values are not those of a CT.
	ReasonNotCT = trunk.ReasonNotCT
	// ReasonGeometry: spacing and directions do not describe a volume.
	ReasonGeometry = trunk.ReasonGeometry
	// ReasonThickSlices: the slices are too far apart or too thick.
	ReasonThickSlices = "thickSlices"
	// ReasonNotAbdomen: the scan shows too little of the abdomen.
	ReasonNotAbdomen = "notAbdomen"
	// ReasonCutOff: the abdominal cavity reaches beyond the scanned field in most
	// of the scan.
	ReasonCutOff = "cavityCutOff"
	// ReasonMetal: metal disturbs too much of the scan.
	ReasonMetal = "metal"
	// ReasonTooLarge: the work needs more memory than Options.MaxBytes.
	ReasonTooLarge = trunk.ReasonTooLarge
)

// ErrOptions marks options outside their documented range.
var ErrOptions = trunk.ErrOptions

// ErrNoMatch: two results have no height in common to lay them on each other.
var ErrNoMatch = errors.New("bowel: the heights of the two series cannot be matched")

// Refusal is the error for a series that gives no reliable measurements.
type Refusal = trunk.Refusal

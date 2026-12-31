package wall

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
	// ReasonNoBody: there is no trunk in the scan.
	ReasonNoBody = trunk.ReasonNoBody
	// ReasonNoLayer: the muscles around the abdomen cannot be told from the fat.
	ReasonNoLayer = "noLayer"
	// ReasonTooLarge: the work needs more memory than Options.MaxBytes.
	ReasonTooLarge = trunk.ReasonTooLarge
)

// Refusal is the error for a series that gives no reliable measurements.
type Refusal = trunk.Refusal

// ErrOptions marks options outside their documented range.
var ErrOptions = trunk.ErrOptions

// ErrNoMatch: two results have no landmark in common to lay them on each other.
var ErrNoMatch = errors.New("wall: the two series have no common landmark")

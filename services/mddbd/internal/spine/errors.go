package spine

import "fmt"

// The reasons of a refusal.
const (
	// ReasonNotCT: the values are not those of a CT.
	ReasonNotCT = "notCt"
	// ReasonGeometry: spacing and directions do not describe a volume.
	ReasonGeometry = "geometry"
	// ReasonThickSlices: the slices are too far apart or too thick for places
	// of endplates.
	ReasonThickSlices = "thickSlices"
	// ReasonNoSpine: no vertebral column is found in the scan.
	ReasonNoSpine = "noSpine"
	// ReasonTooFewVertebrae: fewer than MinVertebrae complete vertebral bodies.
	ReasonTooFewVertebrae = "tooFewVertebrae"
	// ReasonMetal: metal covers too much of the column.
	ReasonMetal = "metal"
	// ReasonTooLarge: the work needs more memory than Options.MaxBytes.
	ReasonTooLarge = "tooLarge"
)

// Refusal is the error for a series that gives no reliable measurements.
type Refusal struct {
	Reason, Message string
	// NeedBytes is the memory the series needs, with ReasonTooLarge.
	NeedBytes int64
}

func (r *Refusal) Error() string { return "spine: " + r.Message }

// refuseSize refuses a series that needs more memory than it may have.
func refuseSize(need, allowed int64) error {
	return &Refusal{ReasonTooLarge, fmt.Sprintf("the series needs %d MiB of memory, more than the %d MiB allowed", need>>20, allowed>>20), need}
}

func refuse(reason, format string, args ...any) error {
	return &Refusal{Reason: reason, Message: fmt.Sprintf(format, args...)}
}

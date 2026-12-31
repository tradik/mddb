package vessels

import (
	"errors"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp/trunk"
)

// The reasons of a refusal. Those of package aorta are passed on as they are,
// because every vessel is followed from there.
const (
	ReasonNotCT       = aorta.ReasonNotCT
	ReasonGeometry    = aorta.ReasonGeometry
	ReasonThickSlices = aorta.ReasonThickSlices
	ReasonNotInView   = aorta.ReasonNotInView
	ReasonUnclear     = aorta.ReasonUnclear
	ReasonMetal       = aorta.ReasonMetal
	ReasonTooLarge    = aorta.ReasonTooLarge
)

// The reasons why there is no tree. ReasonThickSlices is one as well.
const (
	// ReasonNoContrast: the blood holds no contrast agent.
	ReasonNoContrast = "noContrast"
	// ReasonWeakContrast: there is contrast agent, and too little of it to part
	// small vessels from the tissue beside them.
	ReasonWeakContrast = "weakContrast"
	// ReasonOtherPhase: this system is not filled at the time of the scan, or not
	// more than the vessels beside it.
	ReasonOtherPhase = "otherPhase"
	// ReasonNoAnchor: the mask of the organ is missing that tells which vessels
	// these are.
	ReasonNoAnchor = "noAnchor"
	// ReasonNotFound: the vessel the system is followed from does not show.
	ReasonNotFound = "notFound"
)

// ErrPhase: two scans at different times after the contrast agent, or without
// any, do not show the same vessels in the same way.
var ErrPhase = errors.New("vessels: the two series are not at the same phase of the contrast agent")

// ErrNoMatch: no vessel has the same name in both series.
var ErrNoMatch = errors.New("vessels: no named vessel shows in both series")

// Refusal is the error for a series that gives no reliable measurements.
type Refusal = aorta.Refusal

// refused turns a refusal of package trunk into one of this package.
func refused(err error) error {
	var r *trunk.Refusal
	if errors.As(err, &r) {
		return &Refusal{Reason: r.Reason, Message: r.Message, NeedBytes: r.NeedBytes}
	}
	return err
}

// Package locate finds organs, muscles and bones of an adult in a CT series of the
// abdomen, without a point given by a person and without a trained model; Organs
// lists them. It says where an organ is and which voxels may belong to it; package
// segment extracts it from there.
//
// # Method
//
// The series is averaged into cells of about 2.5 mm and turned into the axes of
// the patient, so that the result does not depend on how the patient lay. The
// trunk, the spine, the lowest part of the lungs and the iliac wings are found
// by the values of air and bone, which are the same in every CT. Where an organ
// can lie is stated relative to them (organs.go).
//
// In that part the search begins at the places deepest inside soft tissue. The
// density of the place itself is the middle of the band of values, so scans with
// and without contrast agent need no numbers of their own. From each place
// regions are grown in bands of several widths and cut off their neighbours by
// openings of several radii. Volume, position, size, shape, boundary and
// density of every region are compared with those of the organ. The region with
// the best match is the result, if all checks pass and no other region fits as
// well. Otherwise there is a Refusal and no result.
//
// The gallbladder is searched after the liver, as a sac of fluid at its
// underside (gallbladder.go). It is often removed or empty; then there is none
// to find.
//
// Bones and lungs are told from the rest by the values of bone and air, and from
// each other as sets of cells (part.go): the femoral heads as balls (hips.go), the
// hip bones and the sacrum cut apart where bone is narrow (pelvisbones.go), the
// ribs by their distance from the spine (ribs.go) and the lungs from the gas of the
// bowel (lungs.go). The stomach is found by its gas or its content (stomach.go).
//
// # Limits
//
// The head of the pancreas, the duodenum, the adrenal glands, the prostate and the
// uterus are not looked for: without contrast agent they have the density of what
// they touch, so an outline would not be reliable.
//
// The numbers are those of adults with organs in their usual place. A
// transplanted or missing kidney, situs inversus, an organ much larger or
// smaller than usual and one that merges with a neighbour of the same density
// over a broad contact are refused, or in the last case can include a part of
// the neighbour.
package locate

import (
	"errors"
	"fmt"
	"math"

	"mddb/internal/segment"
)

// Organ names an organ the package can find.
type Organ string

// The organs.
const (
	Liver            Organ = "liver"
	Spleen           Organ = "spleen"
	LeftKidney       Organ = "leftKidney"
	RightKidney      Organ = "rightKidney"
	Gallbladder      Organ = "gallbladder"
	UrinaryBladder   Organ = "urinaryBladder"
	LeftPsoas        Organ = "leftPsoas"
	RightPsoas       Organ = "rightPsoas"
	Pancreas         Organ = "pancreas"
	Stomach          Organ = "stomach"
	LeftHipBone      Organ = "leftHipBone"
	RightHipBone     Organ = "rightHipBone"
	Sacrum           Organ = "sacrum"
	LeftFemoralHead  Organ = "leftFemoralHead"
	RightFemoralHead Organ = "rightFemoralHead"
	LeftLung         Organ = "leftLung"
	RightLung        Organ = "rightLung"
	LeftRibs         Organ = "leftRibs"
	RightRibs        Organ = "rightRibs"
)

// Organs lists them.
func Organs() []Organ {
	return []Organ{
		Liver, Spleen, LeftKidney, RightKidney, Gallbladder, Stomach, Pancreas, UrinaryBladder, LeftPsoas, RightPsoas,
		LeftLung, RightLung, LeftRibs, RightRibs, LeftHipBone, RightHipBone, Sacrum, LeftFemoralHead, RightFemoralHead,
	}
}

// The reasons of a refusal.
const (
	// ReasonGeometry: the slices do not lie across the patient, or are too few.
	ReasonGeometry = "geometry"
	// ReasonNotAbdomen: the scan does not show the abdomen of an adult.
	ReasonNotAbdomen = "notAbdomen"
	// ReasonOutsideRange: the scan ends before the organ, or inside it.
	ReasonOutsideRange = "outsideRange"
	// ReasonAmbiguous: there are regions like the organ, and none fits well or
	// more than one does.
	ReasonAmbiguous = "ambiguous"
	// ReasonNotFound: nothing in the place of the organ looks like it.
	ReasonNotFound = "notFound"
	// ReasonNoSpine: the lowest lumbar vertebra, which parts the sacrum from the
	// spine, is not known.
	ReasonNoSpine = "noSpine"
)

// Refusal is the error for a series in which the organ is not found. Confidence
// and Checks are those of the best region, empty when there was none.
type Refusal struct {
	Reason, Message string
	Confidence      float64
	Checks          []Check
}

func (r *Refusal) Error() string { return r.Message }

func refuse(reason, format string, args ...any) error {
	return &Refusal{Reason: reason, Message: fmt.Sprintf(format, args...)}
}

// Check is one test of plausibility.
type Check struct {
	Name      string `json:"name"`
	Passed    bool   `json:"passed"`
	Statement string `json:"statement"`
}

// Series is a CT series with values in HU.
type Series struct {
	Dims    segment.Dims
	Spacing segment.Spacing
	// The directions of rising column, row and slice numbers in the axes of the
	// patient: x to the left, y to the back, z to the head.
	RowDirection, ColumnDirection, SliceDirection [3]float64
	Reader                                        segment.SliceReader
	// Sacrum is the lower end of the lowest lumbar vertebra, nil when it is not
	// known. Without it the sacrum is not told from the spine.
	Sacrum *Endplate
}

// Endplate is a plane across the spine. Normal points to the head, in the axes of
// the patient.
type Endplate struct {
	Centre segment.Point
	Normal [3]float64
}

// Found is where an organ is and how to extract it.
type Found struct {
	// Seeds are voxels of the organ, one in each piece of it.
	Seeds []segment.Voxel
	// Min and Max are the values of the organ in Reader, which delivers the
	// series averaged over about a cell.
	Min, Max int
	Reader   segment.SliceReader
	// Within holds the voxels that may belong to the organ.
	Within *segment.Mask
	// VolumeMl is about the volume to expect.
	VolumeMl   float64
	Confidence float64
	Checks     []Check
	// CutOff: the scan ends inside the organ.
	CutOff bool
}

// ErrOrgan marks an organ the package does not know.
var ErrOrgan = errors.New("locate: unknown organ")

// Limits in the choice between candidates.
const (
	// likeConfidence is the least confidence of a region that is mentioned,
	// unless the organ has its own.
	likeConfidence = 0.2
	// cutSurface is the part of the surface on the end of the scan from which an
	// organ counts as cut off.
	cutSurface = 0.01
)

// choose returns the one candidate that fits; candidates are sorted.
func (w *window) choose(candidates []*candidate) (*candidate, error) {
	fitting := 0
	for _, c := range candidates {
		if c.fits() {
			fitting++
		}
	}
	if fitting == 1 && candidates[0].fits() {
		return candidates[0], nil
	}
	for _, c := range candidates {
		if fitting == 0 && w.partOf(c) {
			return nil, refuse(ReasonOutsideRange, "the scan ends inside what may be the organ")
		}
	}
	if len(candidates) == 0 || candidates[0].confidence < max(likeConfidence, w.spec.like) {
		return nil, refuse(ReasonNotFound, "nothing in its usual place looks like it")
	}
	refusal := &Refusal{
		Reason: ReasonAmbiguous, Message: "the region most like it does not pass all checks",
		Confidence: rounded(candidates[0].confidence), Checks: candidates[0].checks,
	}
	if fitting > 1 {
		refusal.Message = "more than one region looks like it"
	}
	return nil, refusal
}

// partOf reports whether a region that does not fit may be the visible part of
// the organ: it lies at an end of the scan, in the right place seen from the
// feet, and the scan does not show all the heights the organ usually has.
func (w *window) partOf(c *candidate) bool {
	s, o := &c.shape, &w.spec
	_, _, bottom := w.position(0, 0, float64(-w.z0))
	_, _, top := w.position(0, 0, float64(len(w.frame.x)-1-w.z0))
	return c.checks != nil && c.confidence < likeConfidence && s.cut > cutSurface &&
		o.centreSide.score(s.side) > 0 && o.centreFront.score(s.front) > 0 &&
		(bottom > o.centreHeight.b || top < o.centreHeight.c)
}

func rounded(confidence float64) float64 { return math.Round(confidence*100) / 100 }

// completeCheck names the check that the scan shows all of the organ.
const completeCheck = "complete"

// cutConfidence is what is left of the confidence in an organ that the scan
// does not show completely.
const cutConfidence = 0.7

// found describes the candidate for the extraction.
func (w *window) found(s Series, c *candidate) *Found {
	above := w.spec.above
	if above == 0 {
		above = 2*c.tolerance + denserHU
	}
	f := &Found{
		Seeds: []segment.Voxel{w.source.voxel(w.placeInGrid(c.seed))},
		// Halfway to fat, where the surface of an organ lies in averaged
		// values, and up to vessels a little denser than the organ.
		Min: int(math.Floor((c.middle + fatValue) / 2)), Max: int(math.Ceil(c.middle + above)),
		Reader: newAverager(s, w.source), Within: w.allowed(s.Dims, c),
		VolumeMl: c.shape.volumeMl, Confidence: c.confidence, CutOff: c.shape.cut > cutSurface, Checks: c.checks,
	}
	// The search smoothed the values, so the one voxel the region starts from can lie
	// outside the limits by noise.
	middle := w.SetOf([]int32{int32(c.seed)}) // #nosec G115 -- a grid of a body has far fewer cells than 2^31
	if w.filled != nil {
		for _, i := range c.cells {
			middle[i] = middle[i] || w.filled[i]
		}
	}
	f.Reader = &filledReader{SliceReader: f.Reader, inside: w.voxels(s.Dims, middle), value: int16(c.middle)}
	return f.judgeEnds()
}

// judgeEnds adds the check that the scan shows all of the organ.
func (f *Found) judgeEnds() *Found {
	whole := Check{Name: completeCheck, Passed: !f.CutOff, Statement: "The scan shows all of the organ."}
	if f.CutOff {
		whole.Statement = "The scan ends inside the organ, so its volume is a lower bound."
		f.Confidence *= cutConfidence
	}
	f.Confidence, f.Checks = rounded(f.Confidence), append(f.Checks, whole)
	return f
}

const (
	fatValue = -100
	denserHU = 30
)

func (w *window) placeInGrid(cell int) (x, y, z int) {
	x, y, z = w.Place(cell)
	return x + w.x0, y + w.y0, z + w.z0
}

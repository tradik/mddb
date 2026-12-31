package main

import (
	"cmp"
	"net/http"
	"strings"
	"time"

	"mddb/internal/locate"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// POST /v1/dicom/review and the dicom_review tool: what a person may want to
// look at inside a stored mask, and what changed since other dates. The
// request, its limits and its defaults.

const (
	// dicomReviewOther is the value of organ for a structure that is none of
	// package locate.
	dicomReviewOther = "other"

	dicomReviewDenseMinHu, dicomReviewDenseMinVoxels = 130, 2
	dicomReviewMaxVoxels                             = 10_000
)

// dicomReviewRequest names a mask and says from when on something is listed.
type dicomReviewRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	Mask       string `json:"mask"`
	// Reference is a mask of another date in whose frame places are given in
	// addition.
	Reference string `json:"reference,omitempty"`
	// Organ says what the mask shows when the server did not find it itself
	// and its label is not the name of an organ.
	Organ string `json:"organ,omitempty"`

	MinZ                   *float64 `json:"minZ,omitempty"`
	MinVolumeMl            *float64 `json:"minVolumeMl,omitempty"`
	MinVolumeChangePercent *float64 `json:"minVolumeChangePercent,omitempty"`
	MinMeanChangeHu        *float64 `json:"minMeanChangeHu,omitempty"`
	DenseMinHu             *float64 `json:"denseMinHu,omitempty"`
	DenseMinVoxels         *int     `json:"denseMinVoxels,omitempty"`
	// RaisedMinZ and RaisedMinDifferenceHu say when the density at the place of a
	// focus counts as raised at a date where no focus was found.
	RaisedMinZ            *float64 `json:"raisedMinZ,omitempty"`
	RaisedMinDifferenceHu *float64 `json:"raisedMinDifferenceHu,omitempty"`

	dicomLiverRequest

	// StoneFacts says how the dense foci of a kidney are measured as possible stones;
	// References which published reference values are given.
	StoneFacts *dicomStoneRequest   `json:"stoneFacts,omitempty"`
	References dicomReferenceChoice `json:"references,omitzero"`
	// fociOnly leaves both out: the caller needs the followed foci alone.
	fociOnly bool

	// Novelty also compares small cubes by vectors; nil leaves that out.
	Novelty *dicomNoveltyRequest `json:"novelty,omitempty"`
}

func (q *dicomReviewRequest) collectionName() string { return q.Collection }
func (*dicomReviewRequest) action() string           { return "review" }

// dicomReviewLimit is the range and the default of a number.
type dicomReviewLimit struct {
	name           string
	value          **float64
	usual, low, up float64
}

func (l dicomReviewLimit) check() error {
	if *l.value == nil {
		*l.value = new(l.usual)
	}
	if v := **l.value; !(v >= l.low && v <= l.up) { // NaN too
		return dicomInvalid("%s must be %g to %g", l.name, l.low, l.up)
	}
	return nil
}

func (q *dicomReviewRequest) validate() error {
	if err := cmp.Or(checkDicomSeries(q.Collection, q.Key), checkDicomText("mask", q.Mask, dicomMaxMaskKeyLength, true),
		checkDicomText("reference", q.Reference, dicomMaxMaskKeyLength, false), checkReviewOrgan(q.Organ), q.Novelty.validate()); err != nil {
		return err
	}
	for _, limit := range append(q.limits(), []dicomReviewLimit{
		{"minZ", &q.MinZ, 3, 1, 20},
		{"minVolumeMl", &q.MinVolumeMl, 0.2, 0.01, 1000},
		{"minVolumeChangePercent", &q.MinVolumeChangePercent, 10, 0.1, 1000},
		{"minMeanChangeHu", &q.MinMeanChangeHu, 10, 0.1, 1000},
		{"raisedMinZ", &q.RaisedMinZ, 3, 1, 20},
		{"raisedMinDifferenceHu", &q.RaisedMinDifferenceHu, 20, 1, 1000},
	}...) {
		if err := limit.check(); err != nil {
			return err
		}
	}
	return checkDenseLimits(&q.DenseMinHu, &q.DenseMinVoxels)
}

// laidOn is the frame of the reference of the request; nil without one.
func (q *dicomReviewRequest) laidOn(own *dicomReviewed) *dicomAlignment {
	if q.Reference == "" {
		return nil
	}
	return own.align
}

func checkReviewOrgan(organ string) error {
	if _, known := dicomOrganLabels[locate.Organ(organ)]; organ != "" && organ != dicomReviewOther && !known {
		return dicomInvalid("organ must be %s or one of %v", dicomReviewOther, locate.Organs())
	}
	return nil
}

// checkDenseLimits checks what counts as a dense focus.
func checkDenseLimits(hu **float64, voxels **int) error {
	if err := (dicomReviewLimit{"denseMinHu", hu, dicomReviewDenseMinHu, 50, 3000}).check(); err != nil {
		return err
	}
	if *voxels == nil {
		*voxels = new(dicomReviewDenseMinVoxels)
	}
	if n := **voxels; n < 1 || n > dicomReviewMaxVoxels {
		return dicomInvalid("denseMinVoxels must be 1 to %d", dicomReviewMaxVoxels)
	}
	return nil
}

// dicomOrganOf is what a mask shows: what the request says, the organ the
// server found, or the one its label names. It is empty for anything else.
func dicomOrganOf(said string, mask *dicomMaskInfo) string {
	if said != "" {
		return strings.TrimSuffix(said, dicomReviewOther)
	}
	if mask.Organ != "" || mask.Made != nil { // a model says itself which organ it is
		return mask.Organ
	}
	plain := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, " ", "")) }
	for organ := range dicomOrganLabels {
		if plain(mask.Label) == plain(string(organ)) {
			return string(organ)
		}
	}
	return ""
}

func dicomReviewKind(organ string) review.Kind {
	switch locate.Organ(organ) {
	case locate.LeftKidney, locate.RightKidney:
		return review.Kidney
	case locate.Gallbladder:
		return review.Gallbladder
	case locate.UrinaryBladder:
		return review.Bladder
	case locate.Pancreas:
		return review.Pancreas
	case locate.Stomach, locate.LeftLung, locate.RightLung, locate.LeftRibs, locate.RightRibs, locate.LeftHipBone, locate.RightHipBone,
		locate.Sacrum, locate.LeftFemoralHead, locate.RightFemoralHead:
		return review.Uneven
	}
	return review.Other
}

func (s *Server) handleDicomReview(w http.ResponseWriter, r *http.Request) {
	liftWriteDeadline(w, r)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(dicomSegmentDeadline + dicomSegmentAnswerTime))
	serveDicom(s, w, r, dicomEndpoint[*dicomReviewRequest, *dicomReviewAnswer]{
		method: http.MethodPost, decode: decodeDicomReview, run: s.dicomReview, write: writeDicomJSON[*dicomReviewAnswer],
	})
}

func decodeDicomReview(r *http.Request) (*dicomReviewRequest, error) {
	req := &dicomReviewRequest{}
	return req, decodeDicomBody(r, req)
}

func roundTo(v float64, digits int) float64 { return stats.Rounded(v, digits) }

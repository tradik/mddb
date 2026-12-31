package main

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"mddb/internal/segmenter"
	"mddb/internal/storage"
)

// Which outline of an organ counts when a series has one the server found and
// one of a model, or those of two models. All of them stay stored; reports,
// reviews and analyses use the current one:
//
//  1. not one a person rejected, as long as there is another;
//  2. the one a clinician chose last (POST /v1/dicom/mask/current);
//  3. one a person confirmed;
//  4. one of the server, or of a person, before one of a model;
//  5. of two models, or versions of one, the newest result.
//
// A series without a mask of a model is not affected.

const (
	dicomReviewConfirmed = "confirmed"
	// dicomSortableTime has a fixed length, so that text sorts by time.
	dicomSortableTime = "2006-01-02T15:04:05.000000000Z"
)

var (
	errDicomMaskNoOrgan = dicomReasonError(http.StatusConflict, "noOrgan",
		"this mask shows no organ the server knows, so there is nothing to choose between")
	errDicomMaskRejected = dicomReasonError(http.StatusConflict, "rejected", "this mask was rejected: change its reviewStatus first")
	errDicomMaskDecided  = dicomReasonError(http.StatusConflict, "decided",
		"a person decided about the stored mask of this model, so it was not replaced")
)

// compareOutlines is negative when a counts before b.
func compareOutlines(a, b *dicomMaskInfo) int {
	yes := func(v bool) int {
		if v {
			return 0
		}
		return 1
	}
	newest := 0
	if a.Made != nil && b.Made != nil {
		newest = strings.Compare(b.Made.At, a.Made.At)
	}
	return cmp.Or(
		cmp.Compare(yes(a.ReviewStatus != dicomReviewRejected), yes(b.ReviewStatus != dicomReviewRejected)),
		strings.Compare(b.CurrentSince, a.CurrentSince),
		cmp.Compare(yes(a.ReviewStatus == dicomReviewConfirmed), yes(b.ReviewStatus == dicomReviewConfirmed)),
		cmp.Compare(yes(a.Made == nil), yes(b.Made == nil)),
		newest, strings.Compare(a.Key, b.Key))
}

// replacedOutlines are the keys of the masks that another one stands in for.
func replacedOutlines(masks []dicomMaskInfo) map[string]bool {
	type place struct{ series, organ string }
	groups, modelled := map[place][]*dicomMaskInfo{}, map[place]bool{}
	for i := range masks {
		organ := dicomOrganOf("", &masks[i])
		if organ == "" || masks[i].Focus != nil {
			continue
		}
		at := place{masks[i].SeriesKey, organ}
		groups[at], modelled[at] = append(groups[at], &masks[i]), modelled[at] || masks[i].Made != nil
	}
	replaced := map[string]bool{}
	for at, group := range groups {
		if !modelled[at] {
			continue
		}
		slices.SortFunc(group, compareOutlines)
		for _, mask := range group[1:] {
			replaced[mask.Key] = true
		}
	}
	return replaced
}

// currentOutlines leaves out the masks that another one stands in for.
func currentOutlines(masks []dicomMaskInfo) []dicomMaskInfo {
	replaced := replacedOutlines(masks)
	return slices.DeleteFunc(slices.Clone(masks), func(m dicomMaskInfo) bool { return replaced[m.Key] })
}

// currentLast puts them first, for a caller that takes the last mask.
func currentLast(masks []dicomMaskInfo) []dicomMaskInfo {
	replaced := replacedOutlines(masks)
	slices.SortStableFunc(masks, func(a, b dicomMaskInfo) int {
		switch {
		case replaced[a.Key] == replaced[b.Key]:
			return 0
		case replaced[a.Key]:
			return -1
		}
		return 1
	})
	return masks
}

// currentMasksOf lists the current masks of a series in order of key.
func (s *Server) currentMasksOf(collection, seriesKey string) ([]dicomMaskInfo, error) {
	masks, err := s.dicomMasksOf(collection, seriesKey)
	return currentOutlines(masks), err
}

// dicomOutline is one of the outlines of an organ.
type dicomOutline struct {
	MaskKey string `json:"maskKey"`
	Label   string `json:"label"`
	// Source is builtin, segmenter, seeds or imported; Model is set for segmenter.
	Source       string           `json:"source"`
	Model        *segmenter.Model `json:"model,omitempty"`
	ReviewStatus string           `json:"reviewStatus"`
	Current      bool             `json:"current"`
	// CurrentSince is when a clinician chose it, empty for never.
	CurrentSince string `json:"currentSince,omitempty"`
}

func newDicomOutline(m *dicomMaskInfo, current bool) dicomOutline {
	return dicomOutline{m.Key, m.Label, m.source(), m.model(), m.ReviewStatus, current, m.CurrentSince}
}

// outlinesLike lists the outlines of the organ of a mask in its series, the
// current one first.
func outlinesLike(mask *dicomMaskInfo, masks []dicomMaskInfo) []dicomOutline {
	replaced, organ := replacedOutlines(masks), dicomOrganOf("", mask)
	var same []*dicomMaskInfo
	for i := range masks {
		if m := &masks[i]; m.SeriesKey == mask.SeriesKey && m.Focus == nil && dicomOrganOf("", m) == organ {
			same = append(same, m)
		}
	}
	slices.SortFunc(same, compareOutlines)
	out := make([]dicomOutline, len(same))
	for i, m := range same {
		out[i] = newDicomOutline(m, !replaced[m.Key])
	}
	return out
}

// otherOutlines lists those that were not used, nil for none.
func otherOutlines(used *dicomMaskInfo, masks []dicomMaskInfo) []dicomOutline {
	others := slices.DeleteFunc(outlinesLike(used, masks), func(o dicomOutline) bool { return o.MaskKey == used.Key })
	if len(others) == 0 {
		return nil
	}
	return others
}

// dicomMaskCurrentRequest chooses the outline of an organ that counts.
type dicomMaskCurrentRequest struct {
	Collection string `json:"collection"`
	Mask       string `json:"mask"`
}

func (q *dicomMaskCurrentRequest) collectionName() string { return q.Collection }

func (*dicomMaskCurrentRequest) action() string { return "mask.current" }

func (q *dicomMaskCurrentRequest) validate() error {
	if q.Collection == "" {
		return dicomInvalid("missing collection")
	}
	return checkDicomText("mask", q.Mask, dicomMaxMaskKeyLength, true)
}

// dicomMaskCurrentAnswer lists the outlines of the organ after the choice.
type dicomMaskCurrentAnswer struct {
	Collection string         `json:"collection"`
	SeriesKey  string         `json:"seriesKey"`
	Organ      string         `json:"organ"`
	Outlines   []dicomOutline `json:"outlines"`
}

// handleDicomMaskCurrent serves POST /v1/dicom/mask/current. There is no tool
// for it: which outline counts is for a clinician to say.
func (s *Server) handleDicomMaskCurrent(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomMaskCurrentRequest, *dicomMaskCurrentAnswer]{
		method: http.MethodPost, run: s.chooseDicomMask, write: writeDicomJSON[*dicomMaskCurrentAnswer], writes: true,
		decode: func(r *http.Request) (*dicomMaskCurrentRequest, error) {
			req := &dicomMaskCurrentRequest{}
			return req, decodeDicomBody(r, req)
		},
	})
}

func (s *Server) chooseDicomMask(ctx context.Context, req *dicomMaskCurrentRequest) (*dicomMaskCurrentAnswer, error) {
	doc, err := s.loadDicomKindDoc(ctx, req.Collection, req.Mask, dicomKindMask, errDicomNoMask)
	if err != nil {
		return nil, err
	}
	mask := newDicomMaskInfo(doc)
	organ := dicomOrganOf("", &mask)
	switch {
	case !dicomMeta(doc.Meta).imported():
		return nil, errDicomMaskUnfinished
	case organ == "" || mask.Focus != nil:
		return nil, errDicomMaskNoOrgan
	case mask.ReviewStatus == dicomReviewRejected:
		return nil, errDicomMaskRejected
	}
	if err := s.markCurrent(ctx, req.Collection, &mask, doc); err != nil {
		return nil, err
	}
	masks, err := s.dicomMasksOf(req.Collection, mask.SeriesKey)
	if err != nil {
		return nil, err
	}
	return &dicomMaskCurrentAnswer{req.Collection, mask.SeriesKey, organ, outlinesLike(&mask, masks)}, nil
}

// markCurrent stores that a mask was chosen now. The earlier choice stays in its
// document: the latest one counts.
func (s *Server) markCurrent(ctx context.Context, collection string, mask *dicomMaskInfo, doc *storage.Doc) error {
	series, err := s.loadDicomSeriesDoc(ctx, collection, mask.SeriesKey)
	if err != nil {
		return err
	}
	meta := dicomMeta(maps.Clone(doc.Meta))
	meta.set(dicomMetaCurrentSince, time.Now().UTC().Format(dicomSortableTime))
	dicomMaskMu.Lock()
	defer dicomMaskMu.Unlock()
	_, _, err = s.dicomChildWriter(collection, series).putDocument(mask.Key, meta, doc.ContentMD, true, writeCondition{ExpectedRevision: docRevision(doc)})
	if err != nil {
		return dicomMaskStoreError(err)
	}
	return nil
}

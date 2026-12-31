package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"mddb/internal/storage"
)

// Which outline of an organ counts when a series has one the server found and
// one of a model, or those of two models. All of them stay stored; reports,
// reviews and analyses use the current one:
//
//  1. not one that is out of date, as long as there is another: it cannot be used;
//  2. not one a person rejected, as long as there is another;
//  3. the one a clinician chose last (POST /v1/dicom/mask/current);
//  4. one a person confirmed;
//  5. one of the server, or of a person, before one of a model;
//  6. of two models, or versions of one, the newest result.
//
// A series without a mask of a model is not affected.

const (
	dicomReviewConfirmed = "confirmed"
	// dicomSortableTime has a fixed length, so that text sorts by time.
	dicomSortableTime = "2006-01-02T15:04:05.000000000Z"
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
		cmp.Compare(yes(!a.stale), yes(!b.stale)),
		cmp.Compare(yes(a.ReviewStatus != dicomReviewRejected), yes(b.ReviewStatus != dicomReviewRejected)),
		strings.Compare(b.CurrentSince, a.CurrentSince),
		cmp.Compare(yes(a.ReviewStatus == dicomReviewConfirmed), yes(b.ReviewStatus == dicomReviewConfirmed)),
		cmp.Compare(yes(a.Made == nil), yes(b.Made == nil)),
		newest, strings.Compare(a.Key, b.Key))
}

// replacedOutlines are the keys of the masks that another one stands in for.
func replacedOutlines(masks []dicomMaskInfo) map[string]bool {
	replaced := map[string]bool{}
	for _, group := range outlinesToChoose(masks) {
		slices.SortFunc(group, compareOutlines)
		for _, mask := range group[1:] {
			replaced[mask.Key] = true
		}
	}
	return replaced
}

// organPlace is what outlines have in common of which one counts.
type organPlace struct{ series, organ string }

// outlinesToChoose groups the outlines of an organ in a series, where a model
// made one of them.
func outlinesToChoose(masks []dicomMaskInfo) map[organPlace][]*dicomMaskInfo {
	groups, modelled := map[organPlace][]*dicomMaskInfo{}, map[organPlace]bool{}
	for i := range masks {
		organ := dicomOrganOf("", &masks[i])
		if organ == "" || masks[i].Focus != nil {
			continue
		}
		at := organPlace{masks[i].SeriesKey, organ}
		groups[at], modelled[at] = append(groups[at], &masks[i]), modelled[at] || masks[i].Made != nil
	}
	maps.DeleteFunc(groups, func(at organPlace, group []*dicomMaskInfo) bool { return !modelled[at] || len(group) < 2 })
	return groups
}

// finishedMasks reads the masks of some documents as finishedDicomMasks does, and
// finds out which are out of date where there is a choice.
func (s *Server) finishedMasks(collection string, docs []storage.Doc) []dicomMaskInfo {
	masks := finishedDicomMasks(docs)
	digests := map[string]string{} // by series, empty for one that cannot be read
	for at, group := range outlinesToChoose(masks) {
		digest, known := digests[at.series]
		if !known {
			if doc, err := s.loadDocByRef(collection, at.series, dicomDocumentLang); err == nil {
				if reader, err := s.openVolume(collection, doc.ID); err == nil {
					digest = dicomSeriesDigest(&reader.manifest)
				}
			}
			digests[at.series] = digest
		}
		for _, mask := range group {
			mask.stale = mask.digest != digest
		}
	}
	return masks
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

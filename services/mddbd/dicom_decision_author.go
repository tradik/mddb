package main

import (
	"maps"
	"slices"
	"strconv"
)

// Who decided about a finding, and when. A client writes a decision as a finding with
// meta.reviewStatus (docs/DICOM.md), through the ordinary writes. The server adds
// decidedBy and decidedAt to it: what a client sends for them is not kept, so
// nobody can decide in the name of somebody else.
//
// ownedMeta keeps both while the decision stays the same. A new one is signed by the
// writes that know the caller: adding and updating one document. A batch does not
// sign, and a decision made by one has neither key.

const (
	dicomMetaDecidedBy = "decidedBy" // user name, absent without authentication
	dicomMetaDecidedAt = "decidedAt" // Unix seconds
)

// dicomDecisionStates are the values of reviewStatus that decide, true for those
// that confirm.
var dicomDecisionStates = map[string]bool{"confirmed": true, "relevant": true, "rejected": false, "notRelevant": false}

func isDicomFinding(meta map[string][]string) bool {
	return hasKind(meta, []string{dicomKindFinding})
}

func sameDecision(stored, meta map[string][]string) bool {
	return slices.Equal(stored[dicomMetaReviewStatus], meta[dicomMetaReviewStatus])
}

// keepDecisionAuthor returns meta with the author stored for the same decision, and
// with none for another one. meta itself is not changed.
func keepDecisionAuthor(stored, meta map[string][]string) map[string][]string {
	if !isDicomFinding(meta) {
		return meta
	}
	if !sameDecision(stored, meta) {
		stored = nil
	}
	return withDecisionAuthor(meta, stored[dicomMetaDecidedBy], stored[dicomMetaDecidedAt])
}

// signDecision adds the author of a new decision to what ownedMeta returned.
func signDecision(stored, meta map[string][]string, actor string, now int64) map[string][]string {
	if _, decides := dicomDecisionStates[first(meta[dicomMetaReviewStatus])]; !decides || !isDicomFinding(meta) || sameDecision(stored, meta) {
		return meta
	}
	var by []string
	if actor != "" {
		by = []string{actor}
	}
	return withDecisionAuthor(meta, by, []string{strconv.FormatInt(now, 10)})
}

func withDecisionAuthor(meta map[string][]string, by, at []string) map[string][]string {
	if slices.Equal(meta[dicomMetaDecidedBy], by) && slices.Equal(meta[dicomMetaDecidedAt], at) {
		return meta
	}
	out := maps.Clone(meta)
	for key, values := range map[string][]string{dicomMetaDecidedBy: by, dicomMetaDecidedAt: at} {
		if delete(out, key); len(values) > 0 {
			out[key] = values
		}
	}
	return out
}

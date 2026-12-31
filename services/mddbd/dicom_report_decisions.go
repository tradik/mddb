package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"mddb/internal/storage"
)

// What a clinician decided about the entries of a review. A decision is a
// finding of the series whose key ends in the kind of the entry and its centre,
// as docs/DICOM.md describes.

// The kinds in the keys of decisions.
const (
	decisionFocus   = "focus"
	decisionArea    = "area"
	decisionUnusual = "unusual"
	decisionLiver   = "density-liver"
)

// dicomDecision is one of them.
type dicomDecision struct {
	key       string
	confirmed bool // false for a rejected one
	at, by    string
	used      bool // an entry of a review was found for it
}

type dicomDecisions struct{ list []*dicomDecision }

func newDicomDecisions(findings []storage.Doc) *dicomDecisions {
	return decisionsOf(findings, []string{decisionFocus, decisionArea, decisionUnusual, decisionLiver})
}

// decisionsOf takes the findings whose key begins with one of the kinds.
func decisionsOf(findings []storage.Doc, kinds []string) *dicomDecisions {
	d := &dicomDecisions{}
	for i := range findings {
		f := &findings[i]
		_, name, _ := strings.Cut(f.Key, "/findings/")
		if !slices.ContainsFunc(kinds, func(kind string) bool {
			return name == kind || strings.HasPrefix(name, kind+"-")
		}) {
			continue
		}
		confirms, decides := dicomDecisionStates[first(f.Meta[dicomMetaReviewStatus])]
		if !decides {
			continue
		}
		// A decision without a time of its own has that of its document.
		signed, _ := strconv.ParseInt(first(f.Meta[dicomMetaDecidedAt]), 10, 64)
		at := time.Unix(cmp.Or(signed, f.UpdatedAt, f.AddedAt), 0).UTC().Format(time.RFC3339)
		made := &dicomDecision{key: f.Key, confirmed: confirms, at: at, by: first(f.Meta[dicomMetaDecidedBy])}
		d.list = append(d.list, made)
	}
	return d
}

// about finds the decision about an entry of a series, nil without one: the key
// begins with the kind and ends with the place.
func (d *dicomDecisions) about(seriesKey, kind, place string) *dicomDecision {
	for _, made := range d.list {
		name, ours := strings.CutPrefix(made.key, seriesKey+"/findings/"+kind)
		if ours && (name == place || name != "" && place != "" && strings.HasSuffix(name, place)) {
			made.used = true
			return made
		}
	}
	return nil
}

// notIncluded are the confirmed ones no entry was found for.
func (d *dicomDecisions) notIncluded() []string {
	keys := []string{}
	for _, made := range d.list {
		if made.confirmed && !made.used {
			keys = append(keys, made.key)
		}
	}
	slices.Sort(keys)
	return keys
}

func (d *dicomDecisions) inSeries(seriesKey string) (n int) {
	for _, made := range d.list {
		if strings.HasPrefix(made.key, seriesKey+"/") {
			n++
		}
	}
	return n
}

func centrePlace(c dicomSeed) string { return fmt.Sprintf("-%d-%d-%d", c.Slice, c.Row, c.Column) }

// reportedMasks takes one mask for each organ: of the series about which more
// was decided, else the first by key. Of several outlines in one series it is the
// current one (dicom_mask_current.go).
func reportedMasks(masks []dicomMaskInfo, decisions *dicomDecisions) []dicomMaskInfo {
	best := map[string]dicomMaskInfo{}
	for _, mask := range currentOutlines(masks) {
		organ := dicomOrganOf("", &mask)
		if organ == "" || mask.Focus != nil {
			continue
		}
		if known, seen := best[organ]; !seen || decisions.inSeries(mask.SeriesKey) > decisions.inSeries(known.SeriesKey) {
			best[organ] = mask
		}
	}
	chosen := make([]dicomMaskInfo, 0, len(best))
	for _, mask := range best {
		chosen = append(chosen, mask)
	}
	slices.SortFunc(chosen, func(a, b dicomMaskInfo) int {
		return cmp.Compare(dicomOrganOf("", &a), dicomOrganOf("", &b))
	})
	return chosen
}

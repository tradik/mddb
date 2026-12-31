package main

import (
	"slices"

	"mddb/internal/segmenter"
)

// The outlines of an organ side by side, as answers list them. Which one counts is
// in dicom_mask_current.go.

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

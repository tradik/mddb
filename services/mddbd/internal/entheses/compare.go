package entheses

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

// The values of FocusChange.Status.
const (
	StatusBoth       = "both"
	StatusOnlyBefore = "onlyBefore"
	StatusOnlyAfter  = "onlyAfter"
	// StatusNotComparable: the site was not assessed on the other date.
	StatusNotComparable = "notComparable"
)

const (
	// matchMm is how far apart a focus may lie on two dates, by its place against the
	// femoral head, which is found to about 10 mm.
	matchMm = 12
	// otherSliceMm and otherThresholdHu are the differences that are mentioned.
	otherSliceMm, otherThresholdHu = 1, 50
)

// Change is a value at two dates.
type Change = measured.Change

// Comparison holds two results of the same person against each other.
type Comparison struct {
	Foci      []FocusChange   `json:"foci"`
	Iliopsoas IliopsoasChange `json:"iliopsoas"`
	Warnings  []string        `json:"warnings"`
	Limits    []string        `json:"limits"`
}

// FocusChange is a focus at two dates.
type FocusChange struct {
	Status string `json:"status"`
	Site   string `json:"site"`
	Side   string `json:"side"`
	// Before and After are the numbers in Foci of the two results, from 0.
	Before    *int    `json:"before"`
	After     *int    `json:"after"`
	LongestMm *Change `json:"longestMm"`
	VolumeMm3 *Change `json:"volumeMm3"`
}

// IliopsoasChange are the changes of both muscles, nil where a date lacks them.
type IliopsoasChange struct {
	RightAreaCm2 *Change `json:"rightAreaCm2"`
	LeftAreaCm2  *Change `json:"leftAreaCm2"`
	RightMeanHu  *Change `json:"rightMeanHu"`
	LeftMeanHu   *Change `json:"leftMeanHu"`
}

// Compare compares two results of the same person. A change counts from the Factor
// of the options of the later result on.
func Compare(before, after *Entheses) *Comparison {
	c := &Comparison{Foci: []FocusChange{}, Warnings: []string{}, Limits: []string{
		"A focus is matched by its place against the femoral head. One that is found on one date only may be hidden by thicker slices or another threshold on the other.",
		"The area of the iliopsoas depends on how far the hip is bent and on the exact height of the section.",
	}}
	between := func(a, b *Value, digits int) *Change {
		if a == nil || b == nil {
			return nil
		}
		change := measured.Between(*a, *b, digits, after.Options.Factor)
		return &change
	}
	c.match(before, after, between)
	a, b := &before.Iliopsoas, &after.Iliopsoas
	c.Iliopsoas = IliopsoasChange{
		between(a.Right.AreaCm2, b.Right.AreaCm2, 1), between(a.Left.AreaCm2, b.Left.AreaCm2, 1),
		between(a.Right.MeanHu, b.Right.MeanHu, 0), between(a.Left.MeanHu, b.Left.MeanHu, 0),
	}
	say := func(holds bool, format string, args ...any) {
		if holds {
			c.Warnings = append(c.Warnings, fmt.Sprintf(format, args...))
		}
	}
	off := math.Abs(before.SliceMm - after.SliceMm)
	say(off >= otherSliceMm, "The slices differ by %.1f mm, so small foci may show on one date only.", off)
	say(math.Abs(before.ThresholdHu-after.ThresholdHu) >= otherThresholdHu, "Foci were looked for from %.0f HU on in the earlier scan and from %.0f HU on in the later one, so sizes differ for that reason, too.", before.ThresholdHu, after.ThresholdHu)
	return c
}

func (c *Comparison) match(before, after *Entheses, between func(a, b *Value, digits int) *Change) {
	used := make([]bool, len(after.Foci))
	for i := range before.Foci {
		old := &before.Foci[i]
		best, least := -1, float64(matchMm)
		for j := range after.Foci {
			now := &after.Foci[j]
			if d := trunk.Length(trunk.Minus(old.FromHeadMm, now.FromHeadMm)); !used[j] && old.Side == now.Side && d <= least {
				best, least = j, d
			}
		}
		f := FocusChange{Status: after.seen(old, StatusOnlyBefore), Site: old.Site, Side: old.Side, Before: &i}
		if best >= 0 {
			used[best] = true
			now := &after.Foci[best]
			f.Status, f.After = StatusBoth, &best
			f.LongestMm, f.VolumeMm3 = between(&old.DiametersMm[0], &now.DiametersMm[0], 1), between(&old.VolumeMm3, &now.VolumeMm3, 1)
		}
		c.Foci = append(c.Foci, f)
	}
	for j := range after.Foci {
		if now := &after.Foci[j]; !used[j] {
			c.Foci = append(c.Foci, FocusChange{Status: before.seen(now, StatusOnlyAfter), Site: now.Site, Side: now.Side, After: &j})
		}
	}
}

// seen is the status of a focus this result does not have.
func (out *Entheses) seen(f *Focus, missing string) string {
	for i := range out.Sites {
		if s := &out.Sites[i]; s.Name == f.Site && s.Side == f.Side && s.Assessed {
			return missing
		}
	}
	return StatusNotComparable
}

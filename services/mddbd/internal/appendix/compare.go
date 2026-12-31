package appendix

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
)

// The values of Comparison.Status: on which dates a structure was measured.
const (
	StatusBoth       = "both"
	StatusOnlyBefore = "onlyBefore"
	StatusOnlyAfter  = "onlyAfter"
	StatusNeither    = "neither"
)

// otherSliceMm is the difference in slice thickness that is mentioned.
const otherSliceMm = 1

// Change is a value at two dates.
type Change = measured.Change

// Comparison holds two results of the same person against each other. A change is
// nil when one of its values is missing.
type Comparison struct {
	Status       string `json:"status"`
	StatusBefore string `json:"statusBefore"`
	StatusAfter  string `json:"statusAfter"`

	LargestDiameterMm *Change `json:"largestDiameterMm"`
	LengthMm          *Change `json:"lengthMm"`
	WallMm            *Change `json:"wallMm"`
	// FatDifferenceHu compares how much denser the fat around the tube is than that
	// elsewhere, which does not depend on the scanner.
	FatDifferenceHu *Change `json:"fatDifferenceHu"`
	// Appendicoliths are the numbers of objects of kind KindAppendicolith.
	Appendicoliths CountChange `json:"possibleAppendicoliths"`
	Warnings       []string    `json:"warnings"`
	Limits         []string    `json:"limits"`
}

// CountChange is a number at two dates.
type CountChange struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

const notTheSame = "it is not certain that the appendix was measured on both dates"

// Compare compares two results of the same person. A change counts from the Factor
// of the options of the later result on, and only when the structure was found
// with certainty on both dates.
func Compare(before, after *Appendix) *Comparison {
	c := &Comparison{StatusBefore: before.Status, StatusAfter: after.Status, Status: dates(before.LengthMm != nil, after.LengthMm != nil), Warnings: []string{}, Limits: compareLimits()}
	c.Appendicoliths = CountChange{before.appendicoliths(), after.appendicoliths()}
	certain := before.Status == StatusFound && after.Status == StatusFound
	between := func(a, b *Value, digits int) *Change {
		if a == nil || b == nil {
			return nil
		}
		change := measured.Between(*a, *b, digits, after.Options.Factor)
		if !certain {
			change = change.Unjudged(notTheSame)
		}
		return &change
	}
	c.LargestDiameterMm = between(before.LargestDiameterMm, after.LargestDiameterMm, 1)
	c.LengthMm = between(before.LengthMm, after.LengthMm, 0)
	c.WallMm = between(before.Wall.ThicknessMm, after.Wall.ThicknessMm, 1)
	c.FatDifferenceHu = between(before.Fat.DifferenceHu, after.Fat.DifferenceHu, 0)
	if c.Status == StatusBoth && !certain {
		c.Warnings = append(c.Warnings, "On at least one date the tube may be something else than the appendix, so the differences are not held against their error.")
	}
	if off := math.Abs(before.SliceMm - after.SliceMm); off >= otherSliceMm {
		c.Warnings = append(c.Warnings, fmt.Sprintf("The slices differ by %.1f mm, so a thin tube may show on one date only.", off))
	}
	return c
}

func dates(before, after bool) string {
	switch {
	case before && after:
		return StatusBoth
	case before:
		return StatusOnlyBefore
	case after:
		return StatusOnlyAfter
	}
	return StatusNeither
}

func (out *Appendix) appendicoliths() int {
	n := 0
	for i := range out.DenseContent {
		if out.DenseContent[i].Kind == KindAppendicolith {
			n++
		}
	}
	return n
}

func compareLimits() []string {
	return []string{
		"The appendix moves and fills differently from hour to hour. A difference beyond the measurement error need not be a change of its health.",
		"A structure that was measured on one date only may be hidden on the other. That does not show that it appeared or went away.",
	}
}

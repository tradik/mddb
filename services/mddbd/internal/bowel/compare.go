package bowel

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

const (
	// matchMm is how far apart a change of calibre may lie on two dates. The
	// large bowel is fixed at its ends only.
	matchMm = 40
	// sameRangeMm is by how much the ends of the scanned abdomen may differ for its
	// volumes to be compared.
	sameRangeMm = 20
	// otherSliceMm is the difference in slice thickness that is mentioned.
	otherSliceMm = 1
	// leastAssessed is the part of the large bowel that must hold gas on both
	// dates for the outpouchings to be compared.
	leastAssessed = 0.5
)

// Compare compares two results of the same person, laid on each other by the
// vertebrae or else by the umbilicus. A change counts from the Factor of the
// options of the later result on. The error is ErrNoMatch when the results have
// no landmark in common.
func Compare(before, after *Bowel) (*Comparison, error) {
	shift, by, ok := shiftBetween(before.Landmarks, after.Landmarks)
	if !ok {
		return nil, ErrNoMatch
	}
	c := &Comparison{AlignedBy: by, ShiftMm: shift, Warnings: []string{}, Limits: compareLimits()}
	c.changing(before, after)
	c.widest(before, after)
	c.pouches(before, after)
	c.calibres(before, after)
	c.warn(before, after)
	return c, nil
}

func compareLimits() []string {
	return []string{
		"Gas, fluid and stool in the bowel, its calibre and gas-fluid levels change from hour to hour. A difference beyond the measurement error shows another content at the time of the scan and need not be a change of the bowel.",
		"Only the number of outpouchings and abrupt changes of calibre are matched between the dates. One that is found on one date only may be hidden by content or by collapsed bowel on the other.",
	}
}

// changing compares what differs from hour to hour.
func (c *Comparison) changing(before, after *Bowel) {
	factor := after.Options.Factor
	sameRange := math.Abs(before.FromZMm+c.ShiftMm[2]-after.FromZMm) <= sameRangeMm && math.Abs(before.ToZMm+c.ShiftMm[2]-after.ToZMm) <= sameRangeMm
	between := func(a, b Value, digits int) measured.Change {
		change := measured.Between(a, b, digits, factor)
		if !sameRange {
			change = change.Unjudged("the two series show different parts of the abdomen")
		}
		return change
	}
	a, b := &before.Contents, &after.Contents
	c.Contents = ContentsChange{GasMl: between(a.GasMl, b.GasMl, 1), FluidMl: between(a.FluidMl, b.FluidMl, 1), DenseMl: between(a.DenseMl, b.DenseMl, 1)}
	c.GasOutsideBowelMl = between(before.GasOutsideBowelMl, after.GasOutsideBowelMl, 2)
	count := func(b *Bowel) Value {
		return measured.New(float64(len(b.Levels)), 0, measured.Even(basisSmallLevels, 1)).NotBelow(0)
	}
	c.Levels = between(count(before), count(after), 0)
	if before.Gravity != after.Gravity {
		c.Levels = c.Levels.Unjudged("the person lay in another position, so fluid collects elsewhere")
	}
	if !sameRange {
		c.Warnings = append(c.Warnings, "The two series show different parts of the abdomen, so volumes and counts are not held against their error.")
	}
}

func status(before, after bool) string {
	switch {
	case before && after:
		return StatusBoth
	case before:
		return StatusOnlyBefore
	}
	return StatusOnlyAfter
}

// widest compares the largest calibre of every class.
func (c *Comparison) widest(before, after *Bowel) {
	c.Widest = []WidestChange{}
	find := func(b *Bowel, class string) *Widest {
		for i := range b.Widest {
			if b.Widest[i].Class == class {
				return &b.Widest[i]
			}
		}
		return nil
	}
	for _, class := range classes {
		a, b := find(before, class), find(after, class)
		if a == nil && b == nil {
			continue
		}
		w := WidestChange{Class: class, Status: status(a != nil, b != nil)}
		if w.Status == StatusBoth {
			change := measured.Between(a.CalibreMm, b.CalibreMm, 1, after.Options.Factor)
			w.CalibreMm = &change
		}
		c.Widest = append(c.Widest, w)
	}
}

// pouches compares the number of outpouchings in every quadrant that has some.
func (c *Comparison) pouches(before, after *Bowel) {
	c.Outpouchings = []PouchesChange{}
	hidden := min(before.OutpouchingsAssessed, after.OutpouchingsAssessed) < leastAssessed
	for i, b := range after.PouchesByArea {
		a := before.PouchesByArea[i]
		if a.Count.Value == 0 && b.Count.Value == 0 {
			continue
		}
		change := measured.Between(a.Count, b.Count, 0, after.Options.Factor)
		if hidden {
			change = change.Unjudged("on one of the dates less than half of the large bowel that was followed holds enough gas to show outpouchings")
		}
		c.Outpouchings = append(c.Outpouchings, PouchesChange{b.Quadrant, status(a.Count.Value > 0, b.Count.Value > 0), change})
	}
}

// calibres matches the abrupt changes of calibre by their place.
func (c *Comparison) calibres(before, after *Bowel) {
	c.CalibreChanges = []PlaceChange{}
	used := make([]bool, len(after.PlacesToReview))
	for i := range before.PlacesToReview {
		old := &before.PlacesToReview[i]
		if old.Kind != KindCalibre {
			continue
		}
		best, least := -1, float64(matchMm)
		for j := range after.PlacesToReview {
			now := &after.PlacesToReview[j]
			if d := distance(trunk.Along(old.Centre.Mm, c.ShiftMm, 1), now.Centre.Mm); !used[j] && now.Kind == KindCalibre && d <= least {
				best, least = j, d
			}
		}
		p := PlaceChange{Status: status(true, best >= 0), Before: &i}
		if best >= 0 {
			used[best] = true
			apart := round1(least)
			ratio := measured.Between(old.Measurements[MeasureRatio], after.PlacesToReview[best].Measurements[MeasureRatio], 1, after.Options.Factor)
			p.After, p.ApartMm, p.CalibreRatio = &best, &apart, &ratio
		}
		c.CalibreChanges = append(c.CalibreChanges, p)
	}
	for j := range after.PlacesToReview {
		if after.PlacesToReview[j].Kind == KindCalibre && !used[j] {
			c.CalibreChanges = append(c.CalibreChanges, PlaceChange{Status: StatusOnlyAfter, After: &j})
		}
	}
}

func (c *Comparison) warn(before, after *Bowel) {
	if c.AlignedBy == AlignedByUmbilicus {
		c.Warnings = append(c.Warnings, "The series are laid on each other by the umbilicus, which moves against the bowel and the spine.")
	}
	if before.Gravity != after.Gravity {
		c.Warnings = append(c.Warnings, "The person lay in another position on the two dates. Bowel moves, and gas and fluid collect in other parts of it.")
	}
	if off := math.Abs(before.SliceMm - after.SliceMm); off >= otherSliceMm {
		c.Warnings = append(c.Warnings, fmt.Sprintf("The slices differ by %.1f mm, so small outpouchings and pockets of gas may show on one date only.", off))
	}
}

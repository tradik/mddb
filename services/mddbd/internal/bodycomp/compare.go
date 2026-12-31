package bodycomp

import (
	"errors"
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/spine"
)

// ErrNoMatch: it is not clear which heights of two series are the same.
var ErrNoMatch = errors.New("bodycomp: the heights of the two series cannot be matched")

// The values of Comparison.MatchedBy.
const (
	// MatchedByVertebrae: the vertebrae of both series were laid on each other.
	MatchedByVertebrae = "vertebrae"
	// MatchedByRule: the same rule gave the level in both. Changes are listed and
	// not judged.
	MatchedByRule = "levelRule"
)

// Difference is the change of one measure.
type Difference struct {
	// Measure is the name of the field in Measures or Totals.
	Measure string `json:"measure"`
	Unit    string `json:"unit"`
	measured.Change
}

// Note is a difference between the two scans that a reader has to know.
type Note struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// The values of Note.Kind.
const (
	NotePosition = "position"
	NoteArms     = "arms"
	NoteOutline  = "outlineCut"
	NoteField    = "fieldOfView"
	NoteContrast = "contrastAgent"
	NoteLevel    = "level"
	NoteRange    = "range"
)

// Comparison is what changed from one series of a person to a later one.
type Comparison struct {
	MatchedBy string `json:"matchedBy"`
	// LevelZMm are the heights compared, in the axes of each series.
	LevelZMm [2]float64 `json:"levelZMm"`
	// AtLevel compares the means of the slab at the level.
	AtLevel []Difference `json:"atLevel"`
	// OverRange compares the volumes between the same vertebrae; empty when the
	// scans have too little in common.
	OverRange []Difference `json:"overRange"`
	// RangeZMm are the lower and upper ends of that range in each series.
	RangeZMm [2][2]float64 `json:"rangeZMm"`
	Notes    []Note        `json:"notes"`
	Factor   float64       `json:"factor"`
}

const (
	// minCommonMm is the shortest range that is compared.
	minCommonMm = 30
	// fieldRatio is from which ratio of sizes on two scanned fields differ.
	fieldRatio = 1.1
)

// Compare compares two results of the same person at the same height and over the
// same range. The error is ErrNoMatch when the heights cannot be matched.
func Compare(before, after *Body) (*Comparison, error) {
	c := &Comparison{Factor: after.Options.Factor, AtLevel: []Difference{}, OverRange: []Difference{}}
	var pairs heights
	if before.spine != nil && after.spine != nil {
		if s, err := spine.Compare(before.spine, after.spine, spine.CompareOptions{}); err == nil {
			for _, l := range s.Levels {
				if l.Kind == spine.KindVertebra {
					pairs = append(pairs, [2]float64{l.CentreBefore.Mm[2], l.CentreAfter.Mm[2]})
				}
			}
			c.MatchedBy = MatchedByVertebrae
		}
	}
	if len(pairs) == 0 {
		if before.Reference.Basis != after.Reference.Basis || before.Reference.Basis == BasisMiddle {
			return nil, ErrNoMatch
		}
		pairs, c.MatchedBy = heights{{before.Reference.ZMm, after.Reference.ZMm}}, MatchedByRule
	}
	c.notes(before, after)
	from := before.Reference.ZMm
	c.LevelZMm = [2]float64{measured.Rounded(from, 1), measured.Rounded(pairs.to(from), 1)}
	slab := before.Options.SlabMm
	c.level(before.stack.at(from, slab, slab, &before.Options), after.stack.at(pairs.to(from), slab, slab, &after.Options), before.Position != after.Position)
	c.volumes(before, after, pairs)
	return c, nil
}

// heights are the heights of the same places in two series, from the head to
// the feet.
type heights [][2]float64

// to is the height in the second series: between two places in proportion, and
// beyond them at the same distance.
func (h heights) to(z float64) float64 {
	if last := h[len(h)-1]; z <= last[0] {
		return z - last[0] + last[1]
	}
	for i := 1; i < len(h); i++ {
		upper, lower := h[i-1], h[i]
		if z >= lower[0] && z < upper[0] {
			return lower[1] + (z-lower[0])/(upper[0]-lower[0])*(upper[1]-lower[1])
		}
	}
	return z - h[0][0] + h[0][1]
}

func (h heights) turned() heights {
	out := make(heights, len(h))
	for i, p := range h {
		out[i] = [2]float64{p[1], p[0]}
	}
	return out
}

const byRule = "the level was found by a rule and not by the vertebrae, so a change can come from another height"

func (c *Comparison) add(to *[]Difference, name, unit string, digits int, a, b measured.Value, unjudged string) {
	change := measured.Between(a, b, digits, c.Factor)
	if c.MatchedBy == MatchedByRule {
		unjudged = byRule
	}
	if unjudged != "" {
		change = change.Unjudged(unjudged)
	}
	*to = append(*to, Difference{Measure: name, Unit: unit, Change: change})
}

// level compares two cross-sections. The shape of the body changes with the way
// it lies.
func (c *Comparison) level(a, b Measures, turned bool) {
	shape := ""
	if turned {
		shape = "the patient lay differently, which changes the shape of the trunk"
	}
	to := &c.AtLevel
	c.add(to, "bodyAreaCm2", "cm²", 1, a.BodyAreaCm2, b.BodyAreaCm2, "")
	c.add(to, "circumferenceMm", "mm", 0, a.CircumferenceMm, b.CircumferenceMm, shape)
	c.add(to, "anteroposteriorMm", "mm", 0, a.AnteroposteriorMm, b.AnteroposteriorMm, shape)
	c.add(to, "transverseMm", "mm", 0, a.TransverseMm, b.TransverseMm, shape)
	c.add(to, "subcutaneousFatCm2", "cm²", 1, a.SubcutaneousFatCm2, b.SubcutaneousFatCm2, "")
	c.add(to, "visceralFatCm2", "cm²", 1, a.VisceralFatCm2, b.VisceralFatCm2, "")
	c.add(to, "intermuscularFatCm2", "cm²", 1, a.IntermuscularFatCm2, b.IntermuscularFatCm2, "")
	c.add(to, "muscleCm2", "cm²", 1, a.MuscleCm2, b.MuscleCm2, "")
	if a.VisceralToSubcutaneous != nil && b.VisceralToSubcutaneous != nil {
		c.add(to, "visceralToSubcutaneous", "", 2, *a.VisceralToSubcutaneous, *b.VisceralToSubcutaneous, "")
	}
	if a.MuscleHu != nil && b.MuscleHu != nil {
		contrast := ""
		if c.has(NoteContrast) {
			contrast = "contrast agent was used in one of the scans only, which changes the density of muscle"
		}
		c.add(to, "muscleHu", "HU", 1, *a.MuscleHu, *b.MuscleHu, contrast)
	}
}

func (c *Comparison) has(kind string) bool {
	for _, n := range c.Notes {
		if n.Kind == kind {
			return true
		}
	}
	return false
}

// volumes compares the volumes over the part of the abdomen both series show.
func (c *Comparison) volumes(before, after *Body, pairs heights) {
	back := pairs.turned()
	low, high := max(before.Totals.LowerZMm, back.to(after.Totals.LowerZMm)), min(before.Totals.UpperZMm, back.to(after.Totals.UpperZMm))
	if high-low < minCommonMm {
		c.Notes = append(c.Notes, Note{NoteRange, "The two scans have too little of the abdomen in common to compare volumes."})
		return
	}
	a := before.stack.totals(low, high, before.Options.SlabMm)
	b := after.stack.totals(pairs.to(low), pairs.to(high), after.Options.SlabMm)
	c.RangeZMm = [2][2]float64{{a.LowerZMm, a.UpperZMm}, {b.LowerZMm, b.UpperZMm}}
	c.add(&c.OverRange, "bodyMl", "ml", 0, a.BodyMl, b.BodyMl, "")
	c.add(&c.OverRange, "subcutaneousFatMl", "ml", 0, a.SubcutaneousFatMl, b.SubcutaneousFatMl, "")
	c.add(&c.OverRange, "visceralFatMl", "ml", 0, a.VisceralFatMl, b.VisceralFatMl, "")
}

func (c *Comparison) notes(a, b *Body) {
	c.Notes = []Note{}
	note := func(ok bool, kind, text string) {
		if ok {
			c.Notes = append(c.Notes, Note{kind, text})
		}
	}
	note(a.Position != b.Position, NotePosition,
		"The patient lay differently: "+a.Position+" and then "+b.Position+". Soft tissue moves with the position, so diameters and circumference are not judged.")
	note(a.ArmsBeside != b.ArmsBeside, NoteArms, "In one of the scans arms lie beside the trunk. They press on the outline.")
	note(a.OutlineCut || b.OutlineCut, NoteOutline, "In at least one scan the body reaches beyond the scanned field. Values that are lower bounds are not judged.")
	wide := func(i int) bool { r := a.field[i] / b.field[i]; return r > fieldRatio || r < 1/fieldRatio }
	note(wide(0) || wide(1), NoteField, "The scanned fields have different sizes, so the size of the picture elements differs.")
	stated := func(v *bool) bool { return v != nil && *v }
	note(stated(a.ContrastAgent) != stated(b.ContrastAgent), NoteContrast, "One of the scans was made with contrast agent. It raises the density of muscle.")
	note(c.MatchedBy == MatchedByRule, NoteLevel,
		"The vertebrae could not be matched. The level comes from the same rule in both scans, and changes are listed without a verdict.")
	note(c.MatchedBy == MatchedByVertebrae && math.Abs(a.stack.step-b.stack.step) > 0.5, NoteLevel,
		"The slices of the two scans lie at different distances.")
}

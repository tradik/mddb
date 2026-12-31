package spine

import (
	"errors"
	"math"
)

// ErrNoMatch: it is not clear which levels of two series are the same.
var ErrNoMatch = errors.New("spine: the levels of the two series cannot be matched")

// The values of Comparison.MatchedBy.
const (
	MatchedByLabels = "labels"
	MatchedByShape  = "shape"
)

// Comparison is what changed from one series of a person to a later one.
type Comparison struct {
	// MatchedBy says how the levels were matched: by certain labels in both, or
	// by the sizes of the vertebral bodies and disc spaces.
	MatchedBy string `json:"matchedBy"`
	// Levels lists the levels both series show, from the head to the feet.
	Levels []LevelChange `json:"levels"`
	// ChangesToReview are the marked changes of all levels.
	ChangesToReview []Change       `json:"changesToReview"`
	Warnings        []string       `json:"warnings"`
	Options         CompareOptions `json:"options"`
}

// LevelChange holds the changes of one vertebra, disc space or alignment, or of
// the curve over the levels both series show.
type LevelChange struct {
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	LevelBefore int    `json:"levelBefore"`
	LevelAfter  int    `json:"levelAfter"`
	// CentreBefore and CentreAfter are the places in the two series, nil for a
	// curve.
	CentreBefore *Place   `json:"centreBefore,omitempty"`
	CentreAfter  *Place   `json:"centreAfter,omitempty"`
	Changes      []Change `json:"changes"`
}

// KindCurve is the value of LevelChange.Kind for the angles over all common
// levels.
const KindCurve = "curve"

// Change is one measurement in both series.
type Change struct {
	Label       string  `json:"label"`
	Measurement string  `json:"measurement"`
	Unit        string  `json:"unit"`
	Before      float64 `json:"before"`
	After       float64 `json:"after"`
	Change      float64 `json:"change"`
	// ChangePercent is nil when Before is 0.
	ChangePercent *float64 `json:"changePercent"`
	Threshold     float64  `json:"threshold"`
	// Marked: the change reaches the threshold.
	Marked bool `json:"marked"`
}

// Compare compares two results of the same person, level by level. The error is
// ErrNoMatch when the levels cannot be matched.
func Compare(before, after *Spine, opts CompareOptions) (*Comparison, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	shift, by, err := match(before, after)
	if err != nil {
		return nil, err
	}
	c := &Comparison{MatchedBy: by, ChangesToReview: []Change{}, Warnings: compareWarnings(before, after), Options: opts}
	c.pairs(before, after, shift)
	for _, l := range c.Levels {
		for _, change := range l.Changes {
			if change.Marked {
				c.ChangesToReview = append(c.ChangesToReview, change)
			}
		}
	}
	return c, nil
}

// thickRatio is from which ratio of slice distances on heights are not measured
// alike, softShift the difference in HU that shows another tube voltage or
// contrast agent.
const (
	thickRatio = 1.25
	softShift  = 15
)

func compareWarnings(before, after *Spine) []string {
	out := []string{}
	if r := before.SliceMm / after.SliceMm; r > thickRatio || r < 1/thickRatio {
		out = append(out, "The slices of the two series lie at different distances, which alone changes heights a little.")
	}
	if math.Abs(before.SoftTissueHu-after.SoftTissueHu) > softShift {
		out = append(out, "Soft tissue has another density in the two series, so changes of density may come from the scan or from contrast agent.")
	}
	return out
}

// pairs lists what both series show. Level n before is level n+shift after.
func (c *Comparison) pairs(before, after *Spine, shift int) {
	bodies, discs := map[int]*Vertebra{}, map[int]int{}
	for i := range after.Vertebrae {
		bodies[after.Vertebrae[i].Level] = &after.Vertebrae[i]
	}
	for i := range after.Discs {
		discs[after.Discs[i].UpperLevel] = i
	}
	var first, last [2]*Vertebra
	next := 0
	for i := range before.Discs {
		a := &before.Discs[i]
		for ; next < len(before.Vertebrae) && before.Vertebrae[next].Level <= a.UpperLevel; next++ {
			v := &before.Vertebrae[next]
			if w := bodies[v.Level+shift]; w != nil {
				c.body(v, w)
				if last = [2]*Vertebra{v, w}; first[0] == nil {
					first = last
				}
			}
		}
		if j, ok := discs[a.UpperLevel+shift]; ok {
			c.space(before, after, i, j)
		}
	}
	upper := func(i int) Endplate { return first[i].UpperEndplate }
	lower := func(i int) Endplate { return last[i].LowerEndplate }
	c.add(LevelChange{Kind: KindCurve, Label: first[0].Label + " to " + last[0].Label, LevelBefore: first[0].Level, LevelAfter: first[1].Level},
		measured{"sagittalDegrees", "degrees", upper(0).SagittalDegrees - lower(0).SagittalDegrees, upper(1).SagittalDegrees - lower(1).SagittalDegrees, c.Options.AngleChangeDegrees},
		measured{"coronalDegrees", "degrees", upper(0).CoronalDegrees - lower(0).CoronalDegrees, upper(1).CoronalDegrees - lower(1).CoronalDegrees, c.Options.AngleChangeDegrees})
}

// measured is one value in both series; NaN is one that is missing.
type measured struct {
	name, unit               string
	before, after, threshold float64
}

func (c *Comparison) add(l LevelChange, values ...measured) {
	for _, m := range values {
		if math.IsNaN(m.before) || math.IsNaN(m.after) {
			continue
		}
		change := Change{
			Label: l.Label, Measurement: m.name, Unit: m.unit, Before: rounded(m.before, 2), After: rounded(m.after, 2),
			Change: rounded(m.after-m.before, 2), Threshold: m.threshold,
		}
		change.Marked = math.Abs(change.Change) >= m.threshold
		if change.Before != 0 {
			change.ChangePercent = pointer(100*change.Change/math.Abs(change.Before), 0)
		}
		l.Changes = append(l.Changes, change)
	}
	c.Levels = append(c.Levels, l)
}

func (c *Comparison) body(v, w *Vertebra) {
	o := c.Options
	if v.Metal || w.Metal {
		return
	}
	c.add(LevelChange{
		Kind: KindVertebra, Label: v.Label, LevelBefore: v.Level, LevelAfter: w.Level,
		CentreBefore: &v.Centre, CentreAfter: &w.Centre,
	},
		measured{"anteriorMm", "mm", v.Heights.AnteriorMm, w.Heights.AnteriorMm, o.BodyHeightChangeMm},
		measured{"middleMm", "mm", v.Heights.MiddleMm, w.Heights.MiddleMm, o.BodyHeightChangeMm},
		measured{"posteriorMm", "mm", v.Heights.PosteriorMm, w.Heights.PosteriorMm, o.BodyHeightChangeMm},
		measured{MeasureTrabecular, "HU", orNaN(v.TrabecularHu), orNaN(w.TrabecularHu), o.DensityChangeHu},
		measured{MeasureCanal, "mm", orNaN(v.CanalMm), orNaN(w.CanalMm), o.CanalChangeMm},
		measured{MeasureUpperRim, "mm", v.UpperRim.ExtentMm, w.UpperRim.ExtentMm, o.RimChangeMm},
		measured{MeasureLowerRim, "mm", v.LowerRim.ExtentMm, w.LowerRim.ExtentMm, o.RimChangeMm})
}

func (c *Comparison) space(before, after *Spine, i, j int) {
	o := c.Options
	d, e := &before.Discs[i], &after.Discs[j]
	level := LevelChange{
		Kind: KindDisc, Label: d.Label, LevelBefore: d.UpperLevel, LevelAfter: e.UpperLevel,
		CentreBefore: &d.Centre, CentreAfter: &e.Centre,
	}
	c.add(level,
		measured{"anteriorMm", "mm", d.Heights.AnteriorMm, e.Heights.AnteriorMm, o.DiscHeightChangeMm},
		measured{"middleMm", "mm", d.Heights.MiddleMm, e.Heights.MiddleMm, o.DiscHeightChangeMm},
		measured{"posteriorMm", "mm", d.Heights.PosteriorMm, e.Heights.PosteriorMm, o.DiscHeightChangeMm},
		measured{MeasureGas, "ml", d.GasMl, e.GasMl, o.DiscVolumeChangeMl},
		measured{MeasureCalcium, "ml", orNaN(d.CalciumMl), orNaN(e.CalciumMl), o.DiscVolumeChangeMl})
	a, b := before.alignment(d.UpperLevel), after.alignment(e.UpperLevel)
	if a == nil || b == nil {
		return
	}
	level.Kind = KindAlignment
	c.add(level,
		measured{MeasureSagittal, "mm", a.SagittalMm, b.SagittalMm, o.OffsetChangeMm},
		measured{MeasureCoronal, "mm", a.CoronalMm, b.CoronalMm, o.OffsetChangeMm})
}

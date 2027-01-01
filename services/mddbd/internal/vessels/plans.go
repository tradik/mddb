package vessels

import (
	"fmt"
	"math"
)

// plan says how a system is followed, or why it is not.
type plan struct {
	system       string
	blood, level float64
	trunk        []bool
	// others are the trunks of other systems with blood of the same density.
	others      []bool
	reason, why string
}

// plans decides from the phase which systems can be followed.
func (w *work) plans(v *Vessels) []plan {
	c := &v.Contrast
	artery, veins, portal := w.aorta.LumenHu, math.NaN(), math.NaN()
	if w.cava != nil {
		veins = w.cava.hu
	}
	if c.PortalHu != nil {
		portal = c.PortalHu.Value
	}
	out := []plan{{system: Arterial, blood: artery, trunk: w.trunkSet}, {system: Venous, blood: veins}, {system: Portal, blood: portal, trunk: w.liver}}
	for i := range out {
		p := &out[i]
		p.level = w.soft + levelPart*(p.blood-w.soft)
		p.reason, p.why = w.notFollowed(c.State, p.blood)
	}
	w.apart(out, veins, portal)
	if p := &out[1]; p.reason == "" {
		p.trunk, p.others = w.cavaSet(), w.trunkSet
	}
	if p := &out[2]; p.reason == "" && w.liver == nil {
		p.reason, p.why = ReasonNoAnchor, "Without a mask of the liver the portal system cannot be told from other veins."
	} else if p.reason == "" {
		p.others = w.bothTrunks()
	}
	for i := range out[1:] {
		out[i+1].level = max(out[i+1].level, w.organLevel(out[i+1].blood))
	}
	return out
}

// notFollowed is why a system with blood of this density cannot be followed,
// empty when it can.
func (w *work) notFollowed(state string, blood float64) (reason, why string) {
	thickest := max(w.in.Series.Spacing.Slice, w.in.Series.SliceThicknessMm)
	enhanced := blood - w.soft
	switch {
	case state == StateNone:
		return ReasonNoContrast, "The blood holds no contrast agent, so it has the density of the tissue around it. Only the wall of large vessels beside fat and calcium show, and no branches are followed."
	case thickest > w.opts.MaxSliceMm+0.01:
		return ReasonThickSlices, fmt.Sprintf("Slices of %.1f mm are too thick to follow branches. The limit is %.1f mm.", thickest, w.opts.MaxSliceMm)
	case math.IsNaN(blood):
		return ReasonNotFound, "The vessel the system is followed from does not show."
	case enhanced < enhancedHu:
		return ReasonOtherPhase, "These vessels were not filled with contrast agent at the time of the scan."
	case enhanced < w.opts.MinEnhancementHu:
		return ReasonWeakContrast, fmt.Sprintf("The blood is %.0f HU denser than soft tissue. Branches are followed from %.0f HU on.", enhanced, w.opts.MinEnhancementHu)
	}
	return "", ""
}

// bothTrunks are the cells of the aorta and, when it was found, the vena cava.
func (w *work) bothTrunks() []bool {
	out := append([]bool(nil), w.trunkSet...)
	if w.cava != nil {
		for i, in := range w.cavaSet() {
			out[i] = out[i] || in
		}
	}
	return out
}

// organLevel is halfway between the tissue of the liver and the spleen and the
// blood in their veins.
func (w *work) organLevel(blood float64) float64 {
	level := math.Inf(-1)
	for _, set := range [][]bool{w.liver, w.spleen} {
		var values []int16
		for i, in := range set {
			if in {
				values = append(values, w.lattice.values[i])
			}
		}
		if hu := float64(quantile(values, 0.5)); len(values) > 0 && hu < blood-3*w.noise {
			level = max(level, (hu+blood)/2)
		}
	}
	return level
}

// apart raises the level of a system above the density of a less dense one, and
// drops a system that does not differ enough from a denser one beside it.
func (w *work) apart(plans []plan, veins, portal float64) {
	arteries := &plans[0]
	other := math.Max(orLow(veins), orLow(portal))
	if arteries.reason == "" && other > w.soft+enhancedHu {
		if (other-w.soft)/(arteries.blood-w.soft) > veinsFull {
			arteries.reason, arteries.why = ReasonOtherPhase, "The veins are as dense as the arteries, so branches of the aorta cannot be told from the veins beside them. The aorta itself was measured."
		} else {
			arteries.level = max(arteries.level, (arteries.blood+other)/2)
		}
	}
	for _, p := range plans[1:] {
		if p.reason == "" && (p.blood-w.soft)/(arteries.blood-w.soft) < veinsFull {
			drop(plans, p.system)
		}
	}
}

func drop(plans []plan, system string) {
	for i := range plans {
		if plans[i].system == system {
			plans[i].reason, plans[i].why = ReasonOtherPhase, "These veins hold some contrast agent and much less than the arteries, so their edge beside an artery does not show. Their branches were not followed."
		}
	}
}

func orLow(v float64) float64 {
	if math.IsNaN(v) {
		return math.Inf(-1)
	}
	return v
}

// cavaSet are the cells of the vena cava and of its wall.
func (w *work) cavaSet() []bool {
	l := w.lattice
	set := make([]bool, l.Count())
	for i := range set {
		set[i] = w.cava.holds(l.middle(i), l.Size[0])
	}
	return set
}

package vessels

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
)

const (
	// enhancedHu is from how much above soft tissue on blood counts as holding
	// contrast agent.
	enhancedHu = 40
	// Below veinsEmpty times the enhancement of the aorta the veins are not filled
	// yet, and from veinsFull on they are as dense as the arteries.
	veinsEmpty, veinsFull = 0.35, 0.75
	// urinaryHu is how much denser than the aorta the collecting system is once the
	// kidneys have passed the contrast agent on.
	urinaryHu = 100
	// Layers of a kidney, in mm from its surface.
	cortexMm, medullaFrom, medullaTo = 5, 8, 14
)

func huValue(value, spread, noise float64) Value {
	return measured.New(value, 0, measured.Even("spread along the vessel", spread), measured.Even("noise", noise/3), measured.Even("calibration of the scanner", 4))
}

// phase tells where the contrast agent is. Its statement names the values.
func (w *work) phase() Contrast {
	a := w.aorta
	c := Contrast{
		AortaHu: huValue(a.LumenHu, 0, max(w.noise, 3*a.LumenUncertainty.PlusMinus)), SoftTissueHu: w.soft, Kidneys: []KidneyPhase{},
	}
	artery := a.LumenHu - w.soft
	veins := math.NaN()
	if w.cava != nil {
		v := huValue(w.cava.hu, w.cava.spread, w.noise)
		c.VenaCavaHu = &v
		veins = w.cava.hu - w.soft
	}
	portal := math.NaN()
	if hu, ok := w.portalHu(); ok {
		v := measured.New(hu, 0, measured.Even("steps of the search", portalStep), measured.Even("noise", w.noise/3))
		c.PortalHu = &v
		portal = hu - w.soft
	}
	c.Kidneys = w.kidneys()
	for _, k := range c.Kidneys {
		c.UrinaryContrast = c.UrinaryContrast || k.CollectingHu > max(a.LumenHu, w.soft+enhancedHu)+urinaryHu
	}
	if artery >= enhancedHu && !math.IsNaN(veins) {
		q := measured.Rounded(max(0, veins)/artery, 2)
		c.VeinToArtery = &q
	}
	c.State, c.Statement = stateOf(artery, veins, portal, &c)
	return c
}

// stateOf names the phase from how much denser than soft tissue the vessels are.
// NaN stands for a vessel that does not show.
func stateOf(artery, veins, portal float64, c *Contrast) (state, statement string) {
	say := fmt.Sprintf("The blood of the aorta has %.0f HU", c.AortaHu.Value)
	if c.VenaCavaHu != nil {
		say += fmt.Sprintf(", that of the vena cava %.0f HU", c.VenaCavaHu.Value)
	}
	if c.PortalHu != nil {
		say += fmt.Sprintf(", that of the largest vessel in front of it %.0f HU", c.PortalHu.Value)
	}
	say += fmt.Sprintf(", and soft tissue %.0f HU. ", c.SoftTissueHu)
	unknown := math.IsNaN(veins)
	q := veins / artery
	portalFilled := portal >= 0.5*artery // not for NaN
	switch {
	case artery < enhancedHu && !(veins >= enhancedHu || portal >= enhancedHu):
		if c.UrinaryContrast {
			return StateNone, say + "The vessels hold no contrast agent, and the urinary tract does."
		}
		return StateNone, say + "The vessels hold no contrast agent."
	case artery < enhancedHu:
		return StateMixed, say + "Only the veins hold contrast agent."
	case unknown && artery >= 200:
		return StateArterial, say + "The vena cava does not show. The aorta is as dense as it is only while the arteries fill."
	case unknown:
		return StateMixed, say + "The vena cava does not show, so the phase is not certain."
	case q < veinsEmpty && !portalFilled:
		return StateArterial, say + "The arteries are filled and the veins are not."
	case q < veinsEmpty:
		return StateMixed, say + "The arteries and the portal system are filled, the vena cava is not yet."
	case q < veinsFull:
		return StateMixed, say + "The veins are filled in part."
	case q > 1/veinsFull:
		return StateMixed, say + "The veins are denser than the arteries."
	case c.UrinaryContrast:
		return StateDelayed, say + "Arteries and veins are alike, and the urinary tract holds contrast agent already."
	}
	return StateVenous, say + "Arteries and veins are alike."
}

// kidneys measures the layers of the kidneys that have a mask.
func (w *work) kidneys() []KidneyPhase {
	out := []KidneyPhase{}
	for _, k := range []struct {
		side string
		set  []bool
	}{{"left", w.leftKidney}, {"right", w.rightKidney}} {
		if k.set == nil {
			continue
		}
		cortex, medulla := w.kidneyLayers(k.set)
		if len(cortex) == 0 || len(medulla) == 0 {
			continue
		}
		var all []float64
		// A mask grown by density leaves the collecting system out.
		for i, in := range w.lattice.Close(k.set, medullaFrom) {
			if in {
				all = append(all, float64(w.lattice.values[i]))
			}
		}
		out = append(out, KidneyPhase{
			Side: k.side, CortexHu: huValue(quantile(cortex, 0.5), 0, w.noise), MedullaHu: huValue(quantile(medulla, 0.5), 0, w.noise),
			CollectingHu: measured.Rounded(quantile(all, 0.99), 0),
		})
	}
	return out
}

// kidneyLayers are the densities of a kidney by their depth below its surface.
func (w *work) kidneyLayers(set []bool) (cortex, medulla []float64) {
	for i, d2 := range w.lattice.Distances(set, true) {
		if !set[i] {
			continue
		}
		hu := float64(w.lattice.values[i])
		switch d := math.Sqrt(float64(d2)); {
		case d > w.lattice.Size[0] && d <= cortexMm:
			cortex = append(cortex, hu)
		case d >= medullaFrom && d <= medullaTo:
			medulla = append(medulla, hu)
		}
	}
	return cortex, medulla
}

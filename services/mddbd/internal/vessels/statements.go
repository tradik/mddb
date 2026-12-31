package vessels

import (
	"fmt"

	"mddb/internal/aorta"
)

func iliacAt(i *aorta.Iliac) *Vec {
	if i == nil {
		return nil
	}
	return &i.Centre.Mm
}

func iliacRadius(i *aorta.Iliac) float64 {
	if i == nil {
		return 0
	}
	return i.EquivalentMm / 2
}

// limits say what the analysis cannot do, in every answer.
func limits(smallest float64) []string {
	return []string{
		"An empty list of places does not mean that the vessels are healthy. The coverage of each system says what was looked at.",
		fmt.Sprintf("Vessels thinner than %.1f mm cannot be measured in this scan. A narrowing that leaves less than that is listed as unresolved, without a number.", smallest),
		"The branches were tried out on drawn vessels only, not on scans of patients with contrast agent.",
		"Without contrast agent the lumen does not show, so narrowings, stops and filling defects cannot be seen.",
		"Where a vessel touches bone, bowel with contrast agent or another vessel of the same density, it can be lost or joined to it.",
		"Calcium looks larger than it is, which makes the lumen beside it look narrower.",
	}
}

// warn adds what limits this scan.
func (w *work) warn(v *Vessels) {
	add := func(format string, args ...any) { v.Warnings = append(v.Warnings, fmt.Sprintf(format, args...)) }
	if v.Contrast.State != StateNone && len(w.organSets()) < 4 {
		add("Not all of the kidneys, the liver and the spleen have a mask, so fewer branches get a name.")
	}
	if v.Contrast.UrinaryContrast {
		add("The urinary tract holds contrast agent. Where a ureter touches a vessel, the vessel can be lost.")
	}
	if w.cava == nil {
		add("The vena cava does not show clearly enough to be measured.")
	}
	if w.metal() != nil {
		add("There is metal in the scan. Values near it may be wrong, and nothing within %d mm of it is marked.", metalMm)
	}
	if w.noise > noisy {
		add("The images are noisy, which makes edges less precise and hides thin vessels.")
	}
	if w.aorta.Bifurcation == nil && v.TreeAvailable {
		add("The place where the aorta divides does not show, so the vessels of the legs have no names.")
	}
	for i := range v.Systems {
		s := &v.Systems[i]
		if s.Coverage.Truncated {
			add("The %s system has more branches than are followed. The shortest are missing.", s.System)
		}
		heart := 0
		for k := range s.Segments {
			for _, x := range s.Segments[k].Stations {
				if x.Disturbed == DisturbedHeart {
					heart++
				}
			}
		}
		if heart > 0 {
			add("Vessels near the heart move with it. %d stations there are measured and not compared or marked.", heart)
		}
	}
}

// noisy is the noise in HU from which on it is worth a warning.
const noisy = 25

package locate

import (
	"errors"
	"fmt"
	"math"
)

// The gallbladder is told from the bowel, from cysts and from vessels by its
// place: it lies against the underside of the liver, and is the largest pool of
// fluid there. So the liver is found first.

const (
	// besideLiverMm is how close the gallbladder comes to the liver; between
	// them lie its wall and a little fat.
	besideLiverMm = 9
	// nearLiverMm is how far from the liver the search may begin.
	nearLiverMm = 25
	// Fluid is less dense than the liver by fluidStepHU at least, and never
	// above fluidMax. A fatty liver can be like fluid; then nothing is found.
	fluidStepHU, fluidMin, fluidMax = 14, -22, 32
)

// liverLimits is the part of the surface that borders on the liver. The far end
// of the gallbladder hangs free.
var liverLimits = limits{0.04, 0.12, 1, 2}

// besideLiver leaves for the search the fluid near the liver. The window of the
// liver is cut out of the same grid.
func (w *window) besideLiver(liver *window, region *candidate) {
	set := liver.SetOf(region.cells)
	liver.FillHoles(set)
	inWindow := make([]bool, len(w.values))
	for i, in := range set {
		if !in {
			continue
		}
		x, y, z := liver.Place(i)
		x, y, z = x+liver.x0-w.x0, y+liver.y0-w.y0, z+liver.z0-w.z0
		if x >= 0 && y >= 0 && z >= 0 && x < w.NX && y < w.NY && z < w.NZ {
			inWindow[w.Index(x, y, z)] = true
		}
	}
	w.liver = w.Distances(inWindow, false)
	highest := min(fluidMax, region.middle-fluidStepHU)
	for i, in := range w.soft {
		v := float64(w.values[i])
		w.soft[i] = in && !inWindow[i] && v >= fluidMin && v <= highest
		w.start[i] = w.start[i] && w.soft[i] && w.liver[i] <= nearLiverMm*nearLiverMm
	}
}

// judgeLiver adds the check that the region lies against the liver.
func (w *window) judgeLiver(c *candidate) {
	score := liverLimits.score(c.shape.liver)
	c.confidence *= math.Cbrt(score)
	c.checks = append(c.checks, Check{
		Name: "liver", Passed: score >= passScore,
		Statement: fmt.Sprintf("%.0f %% of its surface lies against the liver.", 100*c.shape.liver),
	})
}

// withoutLiver is the refusal for a scan in which the liver is not found.
func withoutLiver(err error) error {
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		return err
	}
	return &Refusal{Reason: refusal.Reason, Message: "the gallbladder is looked for beside the liver, which is not found: " + refusal.Message}
}

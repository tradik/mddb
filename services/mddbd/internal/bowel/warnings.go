package bowel

import "fmt"

// limits are what the method does not cover, for every result.
func limits() []string {
	return []string{
		"An empty list does not mean that the bowel is normal. Coverage says how much of it was followed.",
		"Collapsed bowel, and bowel filled with fluid only, cannot be followed or measured.",
		"Without contrast agent in the bowel only the parts filled with gas, or with stool that holds gas, are followed.",
		"Changes of the wall, inflammation, polyps and tumours are not assessed. They need contrast agent and a reader; CT colonography is an examination of its own.",
		"The classes of large and small bowel are coarse. They rest on position, calibre, folds and content, and each part says on which of these.",
		"The wall of a distended loop is often thinner than the scan resolves. A round pocket of gas without a visible wall is therefore listed as unclear gas and not as gas outside bowel.",
		"In parts filled with stool the lumen is outlined by the bubbles in it, so calibres there are too small and outpouchings are not looked for.",
		"The marks the measurements are compared with are common starting points and no validated cut-offs.",
	}
}

const (
	// thinSliceMm is up to which slice small pockets are shown in several slices.
	thinSliceMm = 2.5
	// finePixelMm is the largest pixel at which a gap as thin as the wall of the
	// bowel shows beside an outpouching.
	finePixelMm = 1.8
	// endsMm is how close to the end of the scan bowel shows that it goes on.
	endsMm = 6
	// littleFollowed is the followed part from which on nothing is said about it.
	littleFollowed = 0.5
	// streakMl is the unattributed or very dense content that is mentioned.
	streakMl = 5
	// veryDenseHu is the value from which contrast agent causes streaks.
	veryDenseHu = 900
)

func (a *analysis) warn() {
	b := a.out
	say := func(holds bool, format string, args ...any) {
		if holds {
			b.Warnings = append(b.Warnings, fmt.Sprintf(format, args...))
		}
	}
	say(a.cutShare > 0, "The abdominal cavity reaches beyond the scanned field in %.0f %% of the cross-sections. Bowel there is missing.", 100*a.cutShare)
	say(a.metalShare > 0, "There is metal in %.0f %% of the cross-sections. Streaks beside it can look like gas or raise densities.", 100*a.metalShare)
	say(a.sliceMm > thinSliceMm, "Slices of %.1f mm are thick for this measurement. Small pockets of gas and outpouchings can be missed.", a.sliceMm)
	say(a.voxelMm > finePixelMm, "Pixels of %.1f mm are too large to show outpouchings and thin walls.", a.voxelMm)
	say(!a.lungSeen, "The lungs are not in the scan, so its upper part may be missing, and the stomach cannot be told from other bowel.")
	upper, lower := a.atEnds()
	say(upper, "Bowel reaches the upper end of the scan and goes on beyond it.")
	say(lower, "Bowel reaches the lower end of the scan and goes on beyond it.")
	say(a.gravityBasis != GravityByPosition, "The position of the patient is not stated. The direction of gravity comes from the pictures (%s); if it is wrong, gas-fluid levels are missed.", a.gravityBasis)
	say(a.divide.Basis == DivideByScan, "Neither the umbilicus nor the vertebrae are known, so upper and lower are divided in the middle of the scan.")
	say(b.Coverage.TracedShare.Uncertainty.High < littleFollowed || len(b.Segments) == 0, "Little of the bowel holds enough gas or contrast agent to be followed.")
	say(a.unclearDense >= streakMl, "%.0f ml of dense content may lie in vessels, kidneys, the bladder or bowel. It is not counted.", a.unclearDense)
	say(a.streaks(), "Very dense contrast agent causes streaks. Densities and small pockets of gas beside it are unreliable.")
}

// atEnds reports whether lumen lies at the ends of the scan.
func (a *analysis) atEnds() (upper, lower bool) {
	low, high := a.Ends()
	for i, what := range a.what {
		if lumen(what) {
			z := a.place(i)[2]
			upper, lower = upper || z > high[2]-endsMm, lower || z < low[2]+endsMm
		}
	}
	return upper, lower
}

// streaks reports whether there is much very dense contrast agent.
func (a *analysis) streaks() bool {
	n := 0
	for i, what := range a.what {
		if what == dense && a.hu[i] >= veryDenseHu {
			n++
		}
	}
	return a.ml(n) >= streakMl
}

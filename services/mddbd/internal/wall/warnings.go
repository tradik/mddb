package wall

import "fmt"

// limits are what the method does not cover, for every result.
func limits() []string {
	return []string{
		"Herniated spinal discs are not covered. The contrast of soft tissue in the spinal canal is too low for this method; they are read in the images.",
		"Hernias inside the abdomen are not covered.",
		"The scan was made at rest. A defect that opens only when the person strains or stands can be missed.",
		"A protrusion of fat without a visible border cannot be told from the subcutaneous fat. Such places are listed apart as unclear.",
		"The back wall is not looked at: behind 3:30 and 8:30 on the clock there are natural gaps between the muscles.",
		"The distance between the rectus muscles is too small where bowel lies on the thin layer between them and looks like muscle, and too large where a tendinous band makes a muscle thin.",
		"An empty list does not mean that there is no hernia.",
	}
}

const (
	// littleFatMm is the median thickness of fat below which the layers are hard
	// to separate.
	littleFatMm = 8
	// wellAssessed is the share of the wall from which nothing is said about the
	// rest.
	wellAssessed = 0.9
)

func (a *analysis) warn() {
	w := a.wall
	cut, arms := a.beyondTrunk()
	if cut {
		w.say("The body reaches beyond the scanned field. The missing parts of the wall are listed as not assessed.")
	}
	if arms {
		w.say("Arms or objects lie beside the trunk. They were left out, and the outline may be wrong where they touch it.")
	}
	if w.SubcutaneousMm < littleFatMm {
		w.say("There is little fat under the skin, so the layers of the wall are hard to separate and places can be missed.")
	}
	if a.sliceMm > thinSliceMm {
		w.say("Slices of %.1f mm are thick for this measurement. Openings smaller than two slices can be missed.", a.sliceMm)
	}
	if w.AssessedShare < wellAssessed {
		w.say("%.0f %% of the wall between the lowest and the highest assessed level was looked at.", 100*w.AssessedShare)
	}
	w.warnLandmarks()
	if l := w.Midline.WidestLocation; l != nil && l.NearCostalMargin {
		w.say("The rectus muscles are farthest apart beside the ribs. There they run apart towards the edge of the ribs in everyone.")
	}
	if len(w.Levels) == 0 {
		w.say("The names of the vertebrae are not known, so the places have no level.")
	}
}

// say adds a warning.
func (w *Wall) say(format string, args ...any) {
	w.Warnings = append(w.Warnings, fmt.Sprintf(format, args...))
}

// beyondTrunk reports whether the body is cut by the field, and whether something
// lies beside the trunk, at the heights of the wall.
func (a *analysis) beyondTrunk() (cut, arms bool) {
	for z := range a.Grid.NZ {
		at := a.Height(z)
		if at < a.wall.FromZMm || at > a.wall.ToZMm {
			continue
		}
		cut, arms = cut || a.CutMm(z) > 0, arms || a.ArmsCm2[z] > 0
	}
	return cut, arms
}

// warnLandmarks tells which landmarks are missing or doubtful.
func (w *Wall) warnLandmarks() {
	switch {
	case w.Umbilicus == nil:
		w.say("The umbilicus was not found, so places in the midline are not named by it.")
	case !w.Umbilicus.Certain:
		w.say("The umbilicus is doubtful, and so are the names and distances taken from it.")
		if why := w.Umbilicus.Reason; why != "" {
			w.say("Its hollow is shallow: %s.", why)
		}
	}
	if w.Xiphoid != nil && !w.Xiphoid.Certain {
		w.say("The lower end of the sternum is doubtful, and so are the distances from it.")
	}
}

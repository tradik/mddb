package spine

import "fmt"

// confidenceOf is the mean confidence of the levels; one whose endplates are not
// found counts as zero.
func confidenceOf(s *Spine, levels int) float64 {
	var sum float64
	for i := range s.Vertebrae {
		sum += s.Vertebrae[i].Confidence
	}
	return rounded(sum/float64(levels), 2)
}

// thickWarning is the slice distance in mm from which on heights lose precision.
const thickWarning = 1.5

func (a *analysis) warnings(s *Spine, withMetal int) []string {
	out := []string{}
	switch s.LabelBasis {
	case BasisNone:
		out = append(out, "Neither the lowest ribs with the lungs nor the sacrum are clear in the scan, so the levels are numbered from the top.")
	case BasisConflict:
		out = append(out, "The ribs and the sacrum give different names, which happens when the number of vertebrae is unusual, so the levels are numbered from the top.")
	case BasisRibs, BasisSacrum:
		out = append(out, "The names are counted from one landmark, the "+s.LabelBasis+". In a person with an unusual number of vertebrae they are off by one.")
	}
	if step := a.field.slice; step > thickWarning {
		out = append(out, fmt.Sprintf("The slices are %.1f mm apart or thick: heights are less precise than in a scan of thin slices, and calcium in the disc spaces is not measured.", step))
	}
	if withMetal > 0 {
		out = append(out, fmt.Sprintf("There is metal at %d levels. Their values are not compared.", withMetal))
	}
	if missing := len(a.levels.bodies) - len(s.Vertebrae); missing > 0 {
		out = append(out, fmt.Sprintf("%d vertebral bodies are not measured, because the endplates beside them are not clear.", missing))
	}
	if a.unseparated() {
		out = append(out, "A part of the column in the scan is not separated into vertebrae, because no disc space shows there. Its levels are missing here.")
	}
	return out
}

// unseparated reports whether more than a vertebra of the column lies above the
// first disc or, unless that is the sacrum, below the last one.
func (a *analysis) unseparated() bool {
	frames, discs := a.column.frames, a.levels.discs
	above := frames[0].origin[2] - discs[0].frame.origin[2]
	below := discs[len(discs)-1].frame.origin[2] - frames[len(frames)-1].origin[2]
	sacrum := a.names.basis == BasisSacrum || a.names.basis == BasisRibsAndSacrum
	return above > levelMax || below > levelMax && !sacrum
}

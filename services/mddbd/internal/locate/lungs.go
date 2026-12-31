package locate

import "context"

// Lungs: the air of the chest, parted at the middle of the spine, with the vessels
// inside it.

// The lungs in a scan of the abdomen are their lowest parts, so a small one counts.
var lungLimits = limits{20, 60, 4500, 6500}

// lungMax is halfway from air to soft tissue.
const lungMax = -450

func (f *Finder) lungs(context.Context) (map[Organ]*part, error) {
	g, out := f.raw, map[Organ]*part{}
	if f.marks.lungBase >= g.NZ {
		return nil, refuse(ReasonOutsideRange, "the scan shows no lung")
	}
	for organ, side := range map[Organ]float64{LeftLung: 1, RightLung: -1} {
		set := make([]bool, len(g.values))
		for i, in := range f.marks.lung {
			x, _, z := g.Place(i)
			set[i] = in && (float64(x)-f.marks.spineX[z])*side > 0
		}
		g.FillHoles(set)
		g.FillSlices(set)
		out[organ] = newPart(g, set, airValue, lungMax, lungLimits)
	}
	return out, nil
}

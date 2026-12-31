package bowel

import (
	"math"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// abdomen finds the layer around the abdomen, or refuses the series.
func (a *analysis) abdomen(p *trunk.Planes) (*ring, tones, error) {
	t, ok := newTones(p)
	if !ok {
		return nil, t, trunk.Refuse(ReasonNotAbdomen, "the scan does not show a trunk with fat and soft tissue")
	}
	r := newRing(p, t, a.in.Wall)
	planes, metals, cuts, broad := 0, r.metal(), 0, 0
	for z, valid := range r.valid {
		if valid && !r.mostlyLung(z) {
			planes++
			cut, much := r.cutOff(z)
			if cut {
				cuts++
			}
			if much {
				broad++
			}
		}
	}
	if float64(planes)*p.Grid.Size[2] < leastHeightMm {
		return nil, t, trunk.Refuse(ReasonNotAbdomen, "the scan shows less than %d mm of the abdomen", leastHeightMm)
	}
	a.metalShare, a.cutShare = metals, float64(cuts)/float64(planes)
	if a.metalShare > mostMetal {
		return nil, t, trunk.Refuse(ReasonMetal, "metal disturbs %.0f %% of the cross-sections", 100*a.metalShare)
	}
	if share := float64(broad) / float64(planes); share > mostCut {
		return nil, t, trunk.Refuse(ReasonCutOff, "the abdominal cavity reaches beyond the scanned field in %.0f %% of the cross-sections", 100*share)
	}
	return r, t, nil
}

// cellsOf is the set of the cells whose middle lies in a mask.
func (c *scene) cellsOf(m *segment.Mask) []bool {
	set := make([]bool, len(c.what))
	for i, what := range c.what {
		if what == organ {
			v := c.Voxel(c.place(i))
			set[i] = m.At(int(math.Round(v.Slice)), int(math.Round(v.Row)), int(math.Round(v.Column)))
		}
	}
	return set
}

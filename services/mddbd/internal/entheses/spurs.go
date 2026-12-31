package entheses

import (
	"fmt"
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

const (
	// spurMm is half the width of the bone from which a part counts as its body.
	spurMm = 3
	// leastReachMm is how far an outgrowth stands out from the body at least. The
	// edges of a normal bone stand out less.
	leastReachMm = 6
	// nearSiteMm is how close to a site it lies.
	nearSiteMm = 12
	// spurConfidence is low: edges and ridges of bone differ between persons.
	spurConfidence = 0.4
)

// spurs are thin outgrowths of the bone at the sites.
func (s *scene) spurs(sites []Site) []Focus {
	g := &s.Grid
	body := trunk.Open(g, s.filled, spurMm)
	thin := make([]bool, len(body))
	for i, in := range s.filled {
		thin[i] = in && s.bone[i] && !body[i]
	}
	away := g.Distances(body, false)
	var out []Focus
	for _, part := range g.Components(thin, int(s.opts.LeastVolumeMm3/g.CellVolume())) {
		reach, tip := 0.0, part[0]
		edge := false
		for _, i := range part {
			edge = edge || s.AtEdge(int(i), s.mm)
			if d := math.Sqrt(float64(away[i])); d > reach {
				reach, tip = d, i
			}
		}
		_, mm := nearest(sites, s.Place(int(tip)))
		if edge || reach < leastReachMm || math.IsInf(reach, 1) || mm > nearSiteMm || s.isOutline(part) {
			continue
		}
		f := Focus{Focus: s.Measure(part, s.soft, s.noise), Kind: KindAtBone, DistanceToBoneMm: measured.New(0, 0), Confidence: spurConfidence}
		if runsAlong(part, f.DiametersMm[0].Value, away) {
			continue
		}
		s.locate(&f, sites)
		f.Reasons = []string{fmt.Sprintf("it stands out from the bone by %.0f mm and is connected with it", reach)}
		out = append(out, f)
	}
	return out
}

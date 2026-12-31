package appendix

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
)

const (
	// endsMm is how uncertain the two ends of the tube are together.
	endsMm = 6
	// leastWallShare is the part of the stations that must show a wall.
	leastWallShare = 0.25
)

// measure takes the cross-sections along a tube and what they say together.
func (s *scene) measure(c *candidate, out *Appendix) {
	line := evenly(c.line)
	reach := s.maxDiameterMm/2 + 3
	along := 0.0
	for k, p := range line {
		st := s.cut(p, direction(line, k), reach)
		if k > 0 {
			along += trunk.Length(trunk.Minus(p, line[k-1]))
		}
		st.AlongMm = measured.Rounded(along, 1)
		out.Centreline = append(out.Centreline, st)
	}
	stations := out.Centreline
	out.Base, out.Tip = new(s.Where(line[0])), new(s.Where(line[len(line)-1]))
	out.LengthMm = new(measured.New(along, 0, measured.Even(basisEnds, endsMm), measured.Source{Basis: basisSpread, Plus: 0.1 * along}).NotBelow(0))
	s.largest(stations, out)
	out.Wall = s.wall(stations)
	counts := map[string]float64{}
	for i := range stations {
		counts[stations[i].Content] += 1 / float64(len(stations))
	}
	out.Content = Content{round2(counts[ContentGas]), round2(counts[ContentFluid]), round2(counts[ContentDense]), round2(counts[ContentSoft])}
}

// largest is the station with the largest diameter, each taken as the median of
// three so that a single oblique cut does not count. The first ones can hold a part
// of the caecum.
func (s *scene) largest(stations []Station, out *Appendix) {
	const skipMm = 4
	var at []int
	for i := range stations {
		if stations[i].DiameterMm != nil && stations[i].AlongMm >= skipMm {
			at = append(at, i)
		}
	}
	var best *Station
	most := 0.0
	for k := range at {
		var near []float64
		for j := max(0, k-1); j <= min(len(at)-1, k+1); j++ {
			near = append(near, stations[at[j]].DiameterMm.Value)
		}
		if mm := median(near); mm > most {
			best, most = &stations[at[k]], mm
		}
	}
	if best == nil {
		return
	}
	v := best.DiameterMm
	out.LargestDiameterMm = new(measured.New(most, 1, append(v.Uncertainty.Sources, measured.Even(basisSpread, v.Value-most))...).NotBelow(0))
	out.LargestAt = &best.Place
}

// wall is the thickness over the stations that show one.
func (s *scene) wall(stations []Station) Wall {
	var all []float64
	edges := 0
	for i := range stations {
		if stations[i].DiameterMm != nil {
			edges++
		}
		if stations[i].WallMm != nil {
			all = append(all, *stations[i].WallMm)
		}
	}
	w := Wall{MeasuredShare: round2(float64(len(all)) / float64(len(stations)))}
	switch mm := median(all); {
	case edges == 0:
		w.Reason = WallNoOuter
	case w.MeasuredShare < leastWallShare:
		w.Reason = WallNoLumen
	case mm < leastWallPixels*s.InPlaneMm:
		w.Reason = WallTooThin
	default:
		off := make([]float64, len(all))
		for i, v := range all {
			off[i] = max(v-mm, mm-v)
		}
		w.ThicknessMm = new(measured.New(mm, 1, measured.Even(basisVoxel, s.InPlaneMm/2), measured.Even(basisSpread, median(off))).NotBelow(0))
	}
	return w
}

package aorta

import "math"

// summaryOf describes the vessel as a whole. arch is where the part below the
// arch begins.
func (a *analysis) summaryOf(v *vessel, arch int, stations []Station) Summary {
	last := v.sections[len(v.sections)-1].origin
	smoothing, voxel := v.smoothing(), Term{Source: SourceVoxel, PlusMinus: a.series.Spacing.Slice}
	s := Summary{LengthMm: rounded(v.distance(last), 1), TaperUncertainty: Uncertainty{Basis: []Term{}}}
	s.LengthUncertainty = uncertain(1, voxel, Term{Source: SourceEnds, PlusMinus: sectionMm}, Term{Source: SourceCentreline, PlusMinus: smoothing})
	s.StraightUncertainty, s.TortuosityUncertainty = Uncertainty{Basis: []Term{}}, Uncertainty{Basis: []Term{}}
	if arch < len(v.sections)-1 {
		start := v.sections[arch].origin
		straight := last.minus(start).length()
		s.StraightMm, s.Tortuosity = rounded(straight, 1), rounded((v.distance(last)-v.distance(start))/straight, 2)
		s.StraightUncertainty = uncertain(1, voxel, Term{Source: SourceEnds, PlusMinus: sectionMm})
		s.TortuosityUncertainty = uncertain(2, Term{Source: SourceCentreline, PlusMinus: smoothing / straight}, Term{Source: SourceVoxel, PlusMinus: a.series.Spacing.Slice / straight})
	}
	var clear []*Station
	for i := range stations {
		st := &stations[i]
		if !st.BoundaryClear {
			continue
		}
		s.ClearMm += stationMm
		if st.MaxMm > s.MaxMm {
			s.MaxMm, s.MaxStation, s.MaxUncertainty = st.MaxMm, i, st.DiameterUncertainty
		}
		if r := st.WideningRatio; r != nil && (s.MaxWideningRatio == nil || *r > *s.MaxWideningRatio) {
			s.MaxWideningRatio, s.MaxWideningStation, s.MaxWideningUncertainty = r, &st.Index, st.WideningUncertainty
		}
		s.zone(st)
		clear = append(clear, st)
	}
	s.ClearMm = min(s.ClearMm, s.LengthMm)
	s.taper(clear, a.pixel())
	return s
}

// smoothing is by how many mm the line gets shorter when it is smoothed once
// more, which tells how much the smoothing before took from it.
func (v *vessel) smoothing() float64 {
	line := make([]node, len(v.sections))
	for i := range v.sections {
		line[i].at = v.sections[i].origin
	}
	length := func(line []node) (sum float64) {
		for i := 1; i < len(line); i++ {
			sum += line[i].at.minus(line[i-1].at).length()
		}
		return sum
	}
	return math.Abs(length(line) - length(smoothLine(line, lineSigma)))
}

// taper lays a straight line through the diameters of the clear stations. pixel is
// the size of a voxel across the patient.
func (s *Summary) taper(clear []*Station, pixel float64) {
	var n, x, y, xx, xy float64
	for _, st := range clear {
		n, x, y = n+1, x+st.DistanceMm, y+st.EquivalentMm
		xx, xy = xx+st.DistanceMm*st.DistanceMm, xy+st.DistanceMm*st.EquivalentMm
	}
	det := n*xx - x*x
	if n < 3 || det <= 0 {
		return
	}
	slope := (n*xy - x*y) / det
	var off float64
	for _, st := range clear {
		d := st.EquivalentMm - y/n - slope*(st.DistanceMm-x/n)
		off += d * d
	}
	s.TaperMmPer100Mm = rounded(-100*slope, 1)
	// Twice the standard error of the slope: a widening on the way counts as one.
	// An outline a voxel off at one end tilts the line, too.
	span := clear[len(clear)-1].DistanceMm - clear[0].DistanceMm
	s.TaperUncertainty = uncertain(1, Term{Source: SourceSpread, PlusMinus: 200 * math.Sqrt(off/(n-2)*n/det)}, Term{Source: SourceVoxel, PlusMinus: 100 * pixel / span})
}

func (s *Summary) zone(st *Station) {
	for i := range s.Zones {
		if z := &s.Zones[i]; z.Zone == st.Zone {
			if st.MaxMm > z.MaxMm {
				z.MaxMm, z.MaxStation, z.Uncertainty = st.MaxMm, st.Index, st.DiameterUncertainty
			}
			return
		}
	}
	s.Zones = append(s.Zones, ZoneSummary{st.Zone, st.MaxMm, st.DiameterUncertainty, st.Index})
}

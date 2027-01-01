package vessels

import (
	"math"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp/measured"
)

// basisAorta is what the error of a value from package aorta comes from.
const basisAorta = "measurement of the aorta"

// trunkOfAorta is segment 0 of the arterial system, from package aorta.
func (w *work) trunkOfAorta() (Segment, []Node) {
	a := w.aorta
	s := Segment{Parent: -1, To: 1, Name: NameAorta, Basis: "It is the vessel package aorta measured, up to its outer wall."}
	for i := range a.Stations {
		x := &a.Stations[i]
		value := func(mm float64, u aorta.Uncertainty) Value {
			return measured.New(mm, 1, measured.Even(basisAorta, u.PlusMinus))
		}
		s.Stations = append(s.Stations, Station{
			DistanceMm: x.DistanceMm, Centre: x.Centre, RadiusMm: measured.Rounded(x.EquivalentMm/2, 2),
			MaxMm: value(x.MaxMm, x.DiameterUncertainty), MinMm: value(x.MinMm, x.DiameterUncertainty), EquivalentMm: value(x.EquivalentMm, x.DiameterUncertainty),
			LumenHu: x.LumenHu, CalciumMm3: x.CalciumMm3, CalciumShare: x.CalciumShare, ClearShare: x.ClearShare,
		})
	}
	s.LengthMm = measured.New(a.Summary.LengthMm, 1, measured.Even(basisAorta, a.Summary.LengthUncertainty.PlusMinus))
	s.LumenHu = measured.New(a.LumenHu, 0, measured.Even(basisAorta, a.LumenUncertainty.PlusMinus))
	s.CalciumMm3 = measured.New(a.Calcium.VolumeMm3, 1, measured.Even(basisAorta, a.Calcium.VolumeUncertainty.PlusMinus)).NotBelow(0)
	first, last := a.Stations[0].Centre, a.Stations[len(a.Stations)-1].Centre
	return s, []Node{{ID: 0, Kind: NodeOrigin, Centre: first}, {ID: 1, Kind: NodeEnd, Centre: last}}
}

// trunkOfCava is segment 0 of the venous system.
func (w *work) trunkOfCava(cava *VenaCava) (Segment, []Node) {
	s := Segment{Parent: -1, To: 1, Name: NameVenaCava, Basis: "It runs to the right of the aorta in front of the spine. It is cut across the patient.", LumenHu: huValue(w.cava.hu, w.cava.spread, w.noise)}
	length := 0.0
	for i := range cava.Stations {
		x := &cava.Stations[i]
		if i > 0 {
			length += distance(x.Centre.Mm, cava.Stations[i-1].Centre.Mm)
		}
		o := Station{DistanceMm: measured.Rounded(length, 1), Centre: x.Centre, RadiusMm: x.RadiusMm, MaxMm: x.EquivalentMm, MinMm: x.EquivalentMm, EquivalentMm: x.EquivalentMm, LumenHu: x.Hu, ClearShare: 1}
		if !x.BoundaryClear {
			o.Disturbed, o.ClearShare = DisturbedEdge, cavaClear
		}
		s.Stations = append(s.Stations, o)
	}
	s.LengthMm = measured.New(length, 1, measured.Even("distance of the cross-sections", 2*cavaPlaneMm))
	n := len(cava.Stations)
	return s, []Node{{ID: 0, Kind: NodeOrigin, Centre: cava.Stations[0].Centre}, {ID: 1, Kind: NodeEnd, Centre: cava.Stations[n-1].Centre}}
}

// venaCava turns the track into the answer, a station every 5 mm or so.
func (w *work) venaCava(contrast *Contrast) *VenaCava {
	t := w.cava
	if t == nil {
		return nil
	}
	enhanced := t.hu >= w.soft+enhancedHu
	out := &VenaCava{ClearShare: measured.Rounded(t.clear, 2), BoundaryClear: t.clear >= cavaClear, Approximate: !enhanced || contrast.State == StateNone}
	for i := 0; i < len(t.sections); i += 2 {
		r := &t.sections[i]
		mm := 2 * r.radius
		out.Stations = append(out.Stations, CavaStation{
			Centre: w.place(r.at), RadiusMm: measured.Rounded(r.radius, 2), Hu: measured.Rounded(r.hu, 0), BoundaryClear: r.clear >= cavaClear,
			EquivalentMm: measured.New(mm, 1, measured.Even("size of a cell", max(w.lattice.Size[0], w.geometry.Largest())), measured.Even("part of the edge that does not show", 0.5*(1-r.clear)*mm), measured.Even("cross-section across the patient", 0.05*mm), measured.Even("roughness of the outline", 0.5*r.rough*mm)),
		})
	}
	first, last := t.sections[0].at, t.sections[len(t.sections)-1].at
	low := Vec{math.Min(first[0], last[0]) - 40, math.Min(first[1], last[1]) - 40, last[2] - cavaPlaneMm}
	high := Vec{math.Max(first[0], last[0]) + 40, math.Max(first[1], last[1]) + 40, first[2] + cavaPlaneMm}
	out.Mask = w.maskOfPlaces([2]Vec{low, high}, func(p Vec) bool { return t.holds(p, 0) })
	return out
}

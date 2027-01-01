package aorta

import (
	"math"

	"mddb/internal/segment"
)

const (
	// perStation is the number of cross-sections of a station: 5 mm.
	perStation = 2
	stationMm  = perStation * sectionMm
	// outlineEvery is which corners of the outline are given: 24 of 72.
	outlineEvery = 3
	// The adjacent vessel a station is compared with lies this far away in mm, on
	// each side, and needs so many clear stations.
	referenceFrom, referenceTo, referenceLeast = 15, 100, 4
	// shareLeast is the smallest part of the circumference a layer is mentioned for.
	shareLeast = 1.0 / 8
)

// place gives a place in both coordinates.
func (a *affine) both(p vec) Place {
	v := a.voxel(p)
	return Place{
		Voxel: segment.Point{Slice: rounded(v.Slice, 1), Row: rounded(v.Row, 1), Column: rounded(v.Column, 1)},
		Mm:    roundedVec(p, 1),
	}
}

func roundedVec(p vec, digits int) Vec {
	return Vec{rounded(p[0], digits), rounded(p[1], digits), rounded(p[2], digits)}
}

func diametersOf(s *section) Diameters {
	u := s.errors.diameter()
	d := Diameters{
		DiameterUncertainty: u, AreaUncertainty: *u.Times(math.Pi*s.shape.equivalent()/2, 0),
		MaxMm: rounded(s.shape.longest, 1), MinMm: rounded(s.shape.shortest, 1), EquivalentMm: rounded(s.shape.equivalent(), 1),
		AreaMm2: rounded(s.shape.area, 0), Roundness: rounded(s.shape.shortest/s.shape.longest, 2),
		BoundaryClear: s.seen(), ClearShare: rounded(s.clear(), 2),
	}
	if s.limit > s.shape.equivalent() {
		d.UpperLimitMm = pointer(s.limit, 1)
	}
	for i := 0; i < rays; i += outlineEvery {
		r := s.radii[i]
		d.Outline = append(d.Outline, roundedVec(s.place(r*rayDirections[i][0], r*rayDirections[i][1], 0), 1))
	}
	return d
}

// stations puts the cross-sections together, two at a time.
func (a *analysis) stations() []Station {
	sections := a.vessel.sections
	var out []Station
	walked := 0.0
	for i := range sections {
		if i > 0 {
			walked += sections[i].origin.minus(sections[i-1].origin).length()
		}
		if i%perStation != 0 {
			continue
		}
		s := &sections[i]
		st := Station{
			Index: len(out), DistanceMm: rounded(walked, 1), Centre: a.both(s.origin), Direction: roundedVec(s.along, 3),
			Diameters: diametersOf(s), LumenHu: rounded(s.lumen, 0),
			DirectionErrorDegrees: rounded(s.errors.tilt, 1), LumenUncertainty: a.meanError(s.shape.area / 4),
		}
		st.Zone, st.Level = a.zones.of(i, s.origin[2])
		var calcified, hidden [rays]bool
		var calcium amount
		for k := i; k < min(i+perStation, len(sections)); k++ {
			a.detail(&st, k, s.errors.sharp)
			calcium = calcium.plus(a.tube.amounts[k])
			for ray := range rays {
				calcified[ray] = calcified[ray] || a.tube.beside[k][ray]
				hidden[ray] = hidden[ray] || sections[k].hidden[ray]
			}
		}
		st.CalciumMm3, st.CalciumUncertainty = rounded(calcium.volume, 1), calcium.uncertainty()
		st.CalciumShare, st.CalciumHidden = share(&calcified), share(&hidden)
		if st.CalciumShare > 0 {
			// Up to two voxels more or less at each end: those the calcium fills in
			// part, which the threshold leaves out of drawn calcium as well.
			st.CalciumShareUncertainty = uncertain(2, Term{Source: SourceVoxel, PlusMinus: 4 * s.errors.voxel / (math.Pi * s.shape.equivalent())})
		}
		out = append(out, st)
	}
	compareAdjacent(out)
	return out
}

func share(set *[rays]bool) float64 {
	n := 0.0
	for _, v := range set {
		if v {
			n++
		}
	}
	return rounded(n/rays, 2)
}

// detail adds what cross-section k shows inside the outline. sharp is the error
// in mm from the sharpness of its edge.
func (a *analysis) detail(st *Station, k int, sharp float64) {
	s := &a.vessel.sections[k]
	st.Metal = st.Metal || s.metal
	if s.gas > 0 && (st.Gas == nil || s.gas > st.Gas.AreaMm2) {
		st.Gas = &Gas{rounded(s.gas, 1), areaError(s.gas, a.pixel()), a.both(s.place(s.gasAt[0], s.gasAt[1], 0))}
	}
	if !a.vessel.contrast {
		if d := a.dense(s); d != nil && (st.DenseLayer == nil || d.Share > st.DenseLayer.Share) {
			st.DenseLayer = d
		}
		return
	}
	if st.LumenMm2 == nil {
		u := areaError(s.lumenMm2, a.pixel())
		st.LumenMm2, st.LumenMm2Uncertainty = pointer(s.lumenMm2, 0), &u
	}
	if a.split != nil && k == len(a.vessel.sections)-1 {
		return // the wall between the two arteries is neither a layer nor a line
	}
	a.besideBlood(st, s, sharp)
}

// besideBlood adds a second channel and a layer on the wall, which only contrast
// agent shows, when they are larger than those of the station so far.
func (a *analysis) besideBlood(st *Station, s *section, sharp float64) {
	if s.second > 0 && (st.SecondChannel == nil || s.second > st.SecondChannel.AreaMm2) {
		st.SecondChannel = &Channel{
			AreaMm2: rounded(s.second, 0), AreaUncertainty: areaError(s.second, a.pixel()),
			MeanHu: rounded(s.secondHu, 0), MeanUncertainty: a.meanError(s.second), Centre: a.both(s.place(s.secondAt[0], s.secondAt[1], 0)),
		}
	}
	if l := a.layer(s, sharp); l != nil && (st.Layer == nil || l.Share > st.Layer.Share) {
		st.Layer = l
	}
}

// layer describes the part of the wall that is thicker than MinLayerMm.
func (a *analysis) layer(s *section, sharp float64) *Layer {
	part := run(func(ray int) bool { return s.layer[ray] >= a.opts.MinLayerMm })
	if part < shareLeast {
		return nil
	}
	thickest, at := 0.0, 0
	for ray := range rays {
		if mean := (s.layer[(ray+rays-1)%rays] + s.layer[ray] + s.layer[(ray+1)%rays]) / 3; mean > thickest {
			thickest, at = mean, ray
		}
	}
	r := s.radii[at] - thickest/2
	u := uncertain(1, Term{Source: SourceVoxel, PlusMinus: a.pixel()}, Term{Source: SourceSharpness, PlusMinus: sharp})
	return &Layer{rounded(thickest, 1), u, rounded(part, 2), a.both(s.place(r*rayDirections[at][0], r*rayDirections[at][1], 0))}
}

// dense describes the part of the wall that is denser than the blood.
func (a *analysis) dense(s *section) *Dense {
	holds := func(ray int) bool { return s.dense[ray] >= a.opts.MinDenseHu }
	part := run(holds)
	if part < shareLeast {
		return nil
	}
	var sum, n, most float64
	at := 0
	for ray := range rays {
		if holds(ray) {
			sum, n = sum+s.dense[ray], n+1
			if s.dense[ray] > most {
				most, at = s.dense[ray], ray
			}
		}
	}
	r := s.radii[at] - (denseFrom+denseTo)/2
	u := a.meanError(part * math.Pi * s.shape.equivalent() * (denseFrom - denseTo))
	return &Dense{rounded(sum/n, 0), u, rounded(part, 2), a.both(s.place(r*rayDirections[at][0], r*rayDirections[at][1], 0))}
}

// compareAdjacent sets every clear station against the vessel above and below.
// The narrower side counts: a wide part may go on to the other one.
func compareAdjacent(stations []Station) {
	for i := range stations {
		s := &stations[i]
		if !s.BoundaryClear {
			continue
		}
		reference, off := math.Inf(1), 0.0
		for _, sign := range [2]float64{-1, 1} {
			values, errors := referencesOf(stations, s, sign)
			if m := median(values); len(values) >= referenceLeast && m < reference {
				reference, off = m, median(errors)
			}
		}
		if !math.IsInf(reference, 1) {
			s.ReferenceMm, s.WideningRatio = pointer(reference, 1), pointer(s.EquivalentMm/reference, 2)
			ratio := s.EquivalentMm / reference
			u := *s.DiameterUncertainty.Times(1/reference, 2)
			u = uncertain(2, append(u.Basis, Term{Source: SourceReference, PlusMinus: ratio * off / reference})...)
			s.WideningUncertainty = &u
		}
	}
}

// referencesOf are the diameters, with their errors, of the clear stations on one
// side of a station, above for a sign of -1 and below for 1.
func referencesOf(stations []Station, s *Station, sign float64) (values, errors []float64) {
	for j := range stations {
		if away := sign * (stations[j].DistanceMm - s.DistanceMm); stations[j].BoundaryClear && away >= referenceFrom && away <= referenceTo {
			values = append(values, stations[j].EquivalentMm)
			errors = append(errors, stations[j].DiameterUncertainty.PlusMinus)
		}
	}
	return values, errors
}

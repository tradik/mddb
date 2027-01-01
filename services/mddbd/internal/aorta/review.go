package aorta

// The values of Review.Kind and Review.Measurement.
const (
	KindDiameter = "diameter"
	KindWidening = "widening"
	KindIliac    = "iliacDiameter"
	KindLayer    = "layer"
	KindChannel  = "secondChannel"
	KindDense    = "denseLayer"
	KindGas      = "gas"
	KindCalcium  = "calcium"
	KindBoundary = "boundaryUnclear"

	MeasureDiameter = "maxMm"
	MeasureRatio    = "wideningRatio"
	MeasureLayer    = "layerThicknessMm"
	MeasureChannel  = "secondChannelMm2"
	MeasureDense    = "denseLayerHu"
	MeasureGas      = "gasMm2"
	MeasureCalcium  = "calciumShare"
	MeasureUnclear  = "unclearMm"
)

// mark is what is looked for along the stations. value is 0 where a station does
// not count.
type mark struct {
	kind, measurement, unit, reason string
	threshold                       float64
	// least is the number of neighbouring stations it takes.
	least      int
	value      func(s *Station) float64
	comparison func(s *Station) *float64
	centre     func(s *Station) Place
	// error is that of the value.
	error func(s *Station) Uncertainty
}

// marks are all the rules, for the zones above the diaphragm or below it.
func (a *analysis) marks() []mark {
	o := a.opts
	diameter := func(thoracic bool) func(s *Station) float64 {
		return func(s *Station) float64 {
			if s.BoundaryClear && thoracic == s.Zone.thoracic() {
				return s.MaxMm
			}
			return 0
		}
	}
	diameterError := func(s *Station) Uncertainty { return s.DiameterUncertainty }
	return []mark{
		{kind: KindDiameter, measurement: MeasureDiameter, unit: "mm", threshold: o.MaxThoracicMm, least: 1,
			reason: "The outer diameter reaches the limit for the thoracic part.", value: diameter(true), error: diameterError},
		{kind: KindDiameter, measurement: MeasureDiameter, unit: "mm", threshold: o.MaxAbdominalMm, least: 1,
			reason: "The outer diameter reaches the limit for the abdominal part.", value: diameter(false), error: diameterError},
		{kind: KindWidening, measurement: MeasureRatio, unit: "ratio", threshold: o.MaxWideningRatio, least: 1,
			reason:     "The vessel is wide against the adjacent part.",
			value:      func(s *Station) float64 { return orZero(s.WideningRatio) },
			comparison: func(s *Station) *float64 { return s.ReferenceMm }, error: func(s *Station) Uncertainty { return *s.WideningUncertainty }},
		{kind: KindLayer, measurement: MeasureLayer, unit: "mm", threshold: o.MinLayerMm, least: 2,
			reason: "Between the blood with contrast agent and the outer wall lies a layer that does not take up contrast agent.",
			value: func(s *Station) float64 {
				if s.Layer == nil || s.Layer.Share < o.MinLayerShare {
					return 0
				}
				return s.Layer.ThicknessMm
			}, centre: func(s *Station) Place { return s.Layer.Centre }, error: func(s *Station) Uncertainty { return s.Layer.Uncertainty }},
		{kind: KindChannel, measurement: MeasureChannel, unit: "mm²", threshold: o.MinChannelMm2, least: 2,
			reason: "A thin line parts the blood in the vessel into two channels.",
			value: func(s *Station) float64 {
				if s.SecondChannel == nil {
					return 0
				}
				return s.SecondChannel.AreaMm2
			}, centre: func(s *Station) Place { return s.SecondChannel.Centre }, error: func(s *Station) Uncertainty { return s.SecondChannel.AreaUncertainty }},
		{kind: KindDense, measurement: MeasureDense, unit: "HU", threshold: o.MinDenseHu, least: 2,
			reason: "In a scan without contrast agent a part of the wall is denser than the blood.",
			value: func(s *Station) float64 {
				if s.DenseLayer == nil || s.DenseLayer.Share < o.MinDenseShare || !s.BoundaryClear {
					return 0
				}
				return s.DenseLayer.ExcessHu
			}, centre: func(s *Station) Place { return s.DenseLayer.Centre }, error: func(s *Station) Uncertainty { return s.DenseLayer.Uncertainty }},
		{kind: KindGas, measurement: MeasureGas, unit: "mm²", threshold: o.MinGasMm2, least: 1,
			reason: "There is a small spot with the density of gas in the vessel or at its wall.",
			value: func(s *Station) float64 {
				if s.Gas == nil {
					return 0
				}
				return s.Gas.AreaMm2
			}, centre: func(s *Station) Place { return s.Gas.Centre }, error: func(s *Station) Uncertainty { return s.Gas.Uncertainty }},
		{kind: KindCalcium, measurement: MeasureCalcium, unit: "ratio", threshold: o.MinCalciumShare, least: 1,
			reason: "The wall holds calcium on a large part of its circumference.",
			value:  func(s *Station) float64 { return s.CalciumShare }, error: func(s *Station) Uncertainty { return s.CalciumShareUncertainty }},
	}
}

func orZero(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

// review lists the measurements beyond the thresholds.
func (a *analysis) review(out *Aorta) []Review {
	list := []Review{}
	for _, m := range a.marks() {
		list = append(list, a.along(out.Stations, m)...)
	}
	if out.Bifurcation != nil {
		for _, i := range [2]*Iliac{out.Bifurcation.LeftIliac, out.Bifurcation.RightIliac} {
			if i != nil && i.BoundaryClear && i.MaxMm >= a.opts.MaxIliacMm {
				list = append(list, Review{
					Kind: KindIliac, Station: -1, FromStation: -1, ToStation: -1, Zone: ZoneUnknown, Measurement: MeasureDiameter, Value: i.MaxMm,
					Unit: "mm", Threshold: a.opts.MaxIliacMm, Uncertainty: i.DiameterUncertainty,
					BeyondMeasurementError: i.MaxMm-i.DiameterUncertainty.PlusMinus >= a.opts.MaxIliacMm, Reason: "The outer diameter of a common iliac artery reaches the limit.",
					Centre: i.Centre, Box: a.boxAround(i.Outline),
				})
			}
		}
	}
	return append(list, a.unclear(out.Stations)...)
}

// along finds the parts of the vessel a rule marks. One station that does not
// reach the threshold does not part them.
func (a *analysis) along(stations []Station, m mark) []Review {
	var list []Review
	reaches := func(i int) bool { return i < len(stations) && m.value(&stations[i]) >= m.threshold }
	for i := 0; i < len(stations); i++ {
		if !reaches(i) {
			continue
		}
		from, worst := i, i
		for reaches(i+1) || reaches(i+2) {
			i++
			if m.value(&stations[i]) > m.value(&stations[worst]) {
				worst = i
			}
		}
		if i-from+1 < m.least {
			continue
		}
		r := a.part(stations, from, i, worst)
		m.fill(&r, &stations[worst])
		list = append(list, r)
	}
	return list
}

// fill adds to a review what the rule says about the worst station.
func (m *mark) fill(r *Review, s *Station) {
	r.Kind, r.Measurement, r.Unit, r.Reason, r.Threshold, r.Value = m.kind, m.measurement, m.unit, m.reason, m.threshold, m.value(s)
	r.Uncertainty = m.error(s)
	r.BeyondMeasurementError = r.Value-r.Uncertainty.PlusMinus >= r.Threshold
	if m.comparison != nil {
		r.Comparison = m.comparison(s)
	}
	if m.centre != nil {
		r.Centre = m.centre(s)
	}
}

// part is a review of the stations from the first to the last one.
func (a *analysis) part(stations []Station, from, to, worst int) Review {
	var corners []Vec
	for _, s := range stations[from : to+1] {
		corners = append(corners, s.Outline...)
	}
	s := &stations[worst]
	return Review{
		Station: worst, FromStation: from, ToStation: to, LengthMm: float64(to-from+1) * stationMm,
		Zone: s.Zone, Level: s.Level, Centre: s.Centre, Box: a.boxAround(corners),
	}
}

func (a *analysis) boxAround(corners []Vec) Box {
	b := newBounds()
	for _, p := range corners {
		b.add(a.voxel(vec(p)))
	}
	return boxOf(b.box(a.series.Dims))
}

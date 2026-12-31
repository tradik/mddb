package aorta

// unclear lists the parts whose edge does not show, when they are long or the
// vessel can be as wide there as a limit. The comparison is the diameter it can
// have.
func (a *analysis) unclear(stations []Station) []Review {
	var list []Review
	for i := 0; i < len(stations); i++ {
		if stations[i].BoundaryClear {
			continue
		}
		from, worst := i, i
		for ; i+1 < len(stations) && !stations[i+1].BoundaryClear; i++ {
			if orZero(stations[i+1].UpperLimitMm) > orZero(stations[worst].UpperLimitMm) {
				worst = i + 1
			}
		}
		r := a.part(stations, from, i, worst)
		limit := a.opts.MaxAbdominalMm
		if r.Zone.thoracic() {
			limit = a.opts.MaxThoracicMm
		}
		if r.LengthMm < a.opts.MinUnclearMm && orZero(stations[worst].UpperLimitMm) < limit {
			continue
		}
		r.Kind, r.Measurement, r.Unit, r.Value, r.Threshold = KindBoundary, MeasureUnclear, "mm", r.LengthMm, a.opts.MinUnclearMm
		r.Uncertainty = uncertain(1, Term{Source: SourceEnds, PlusMinus: stationMm})
		r.BeyondMeasurementError = r.Value-stationMm >= r.Threshold
		r.Comparison = stations[worst].UpperLimitMm
		r.Reason = "The edge of the vessel does not show, because tissue of the same density touches it. The comparison is the diameter in mm with all of that tissue."
		list = append(list, r)
	}
	return list
}

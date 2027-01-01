package main

import (
	"mddb/internal/stats"
)

// The part of a report about dates: series, changes and trends.

// dicomReportLeastDays is the shortest time a rate per year is given for. Over
// a shorter one the error of the rate is larger than any change.
const dicomReportLeastDays = 30

func (t *dicomReportTime) init() {
	t.Dates, t.Changes, t.Trends = []dicomReportDate{}, []dicomReportChange{}, []dicomReportTrend{}
}

func newReportDate(date, study string) dicomReportDate {
	return dicomReportDate{StudyDate: date, DaysBefore: daysBetween(date, study), When: timeBefore(date, study)}
}

func newReportChange(from, to, study string) dicomReportChange {
	return dicomReportChange{
		FromDate: from, ToDate: to, From: timeBefore(from, study), To: timeBefore(to, study), Days: daysBetween(from, to),
		Flagged: []string{}, Limits: []string{},
	}
}

// add adds the difference of a measure. percent is nil where a relative change
// has no meaning, as for a density in HU, whose zero is water.
func (c *dicomReportChange) add(name string, difference float64, u *stats.Uncertainty, percent *dicomReportValue) {
	d := dicomReportDifference{
		Name: name, Unit: dicomReportCatalog[name].unit, Difference: dicomReportValue{difference, u}, Beyond: stats.Beyond(difference, u), Percent: percent,
	}
	if c.Days != nil && *c.Days >= dicomReportLeastDays {
		perYear := dicomDaysPerYear / float64(*c.Days)
		d.PerYear = &dicomReportValue{stats.Rounded(difference*perYear, 2), u.Times(perYear, 2)}
	}
	c.Differences = append(c.Differences, d)
}

// percentChange is the change of a size relative to the one before; nil when
// that is nothing.
func percentChange(before, after float64, ofBefore, ofAfter *stats.Uncertainty) *dicomReportValue {
	if before <= 0 {
		return nil
	}
	return &dicomReportValue{stats.Rounded(100*(after-before)/before, 1), stats.Ratio(4, after, before, ofAfter, ofBefore).Times(100, 1)}
}

// fitTrends fits a line to each of the named measures that has enough dates.
func (t *dicomReportTime) fitTrends(names ...string) {
	most := 0
	for _, name := range names {
		var years, values []float64
		for _, date := range t.Dates {
			for _, m := range date.Measures {
				if m.Name == name && date.DaysBefore != nil {
					years, values = append(years, -float64(*date.DaysBefore)/dicomDaysPerYear), append(values, m.Value)
				}
			}
		}
		most = max(most, len(years))
		if trend := stats.TrendOf(years, values); trend != nil {
			t.Trends = append(t.Trends, dicomReportTrend{Name: name, Unit: dicomReportCatalog[name].unit + "/year", Trend: *trend})
		}
	}
	if len(t.Trends) == 0 {
		t.TrendNote = fewDates(most)
	}
}

// reportOverTime follows the size and density of an organ.
func (a *dicomReviewAnswer) reportOverTime() dicomReportTime {
	var t dicomReportTime
	t.init()
	for _, d := range a.Dates {
		if d.StudyDate > a.StudyDate {
			continue
		}
		date := newReportDate(d.StudyDate, a.StudyDate)
		date.Measures = a.measuresAt(&d)
		t.Dates = append(t.Dates, date)
	}
	for _, c := range a.Changes {
		if c.ToDate > a.StudyDate {
			continue
		}
		t.Changes = append(t.Changes, a.reportChange(&c))
	}
	t.fitTrends("volumeMl", "meanHu", "liverMinusSpleenHu")
	return t
}

// measuresAt are the size and density of the organ at one date.
func (a *dicomReviewAnswer) measuresAt(d *dicomReviewDateAnswer) []dicomReportMeasure {
	var l dicomMeasures
	l.add("volumeMl", d.VolumeMl, d.Uncertainty["volumeMl"])
	l.add("meanHu", &d.MeanHu, d.Uncertainty["meanHu"])
	if a.LiverDensity != nil {
		for _, seen := range a.LiverDensity.Dates {
			if seen.SeriesKey == d.SeriesKey {
				l.addLiver(&seen.dicomLiverValues)
			}
		}
	}
	return l
}

// reportChange is a change between two dates as the report gives it.
func (a *dicomReviewAnswer) reportChange(c *dicomReviewChange) dicomReportChange {
	change := newReportChange(c.FromDate, c.ToDate, a.StudyDate)
	change.Flagged, change.Limits = append(change.Flagged, c.Flagged...), append(change.Limits, c.Limits...)
	if c.VolumeDifferenceMl != nil {
		change.add("volumeMl", *c.VolumeDifferenceMl, c.Uncertainty["volumeDifferenceMl"], &dicomReportValue{*c.VolumePercent, c.Uncertainty["volumePercent"]})
	}
	change.add("meanHu", c.MeanDifferenceHu, c.Uncertainty["meanDifferenceHu"], nil)
	if a.LiverDensity != nil {
		change.addLiver(a.LiverDensity.Changes, c)
	}
	return change
}

func (c *dicomReportChange) addLiver(changes []dicomLiverChange, same *dicomReviewChange) {
	for _, l := range changes {
		if l.FromDate != same.FromDate || l.ToDate != same.ToDate {
			continue
		}
		if l.LiverMinusSpleenDifferenceHu != nil {
			c.add("liverMinusSpleenHu", *l.LiverMinusSpleenDifferenceHu, l.Uncertainty["liverMinusSpleenDifferenceHu"], nil)
		}
		c.Limits = append(c.Limits, l.Limits...)
	}
}

// reportHistory follows a dense focus; nil when no date up to that of the study
// shows it.
func (a *dicomReviewAnswer) reportHistory(h *dicomFocusHistory) *dicomReportTime {
	t := &dicomReportTime{}
	t.init()
	seen := false
	byDate := map[string]*dicomDenseFocus{}
	for i := range h.Dates {
		d := &h.Dates[i]
		if d.StudyDate > a.StudyDate {
			continue
		}
		l := dicomMeasures{} // a date without a place still has a list
		if f := d.Focus; f != nil {
			seen, byDate[d.StudyDate] = true, f
			l.addFocusSize(f)
		}
		l.add("displacementMm", d.DisplacementMm, d.Uncertainty["displacementMm"])
		date := newReportDate(d.StudyDate, a.StudyDate)
		date.Classification, date.Reason = d.Classification, d.Reason
		if p := d.Place; p != nil {
			date.Place, date.ExpectedFalseMarkRate = &p.Centre, p.ExpectedFalseMarkRate
			l.add("placePeakHu", &p.PeakHu, p.Uncertainty["peakHu"])
			l.add("placeDifferenceHu", &p.DifferenceHu, nil)
			l.add("placeZRobust", p.FromThem.ZRobust, nil)
			l.add("placeCnr", p.FromThem.CNR, nil)
			l.add("placeRadiusMm", &p.RadiusMm, nil)
		}
		date.Measures = l
		t.Dates = append(t.Dates, date)
		if c, f := d.Change, d.Focus; c != nil {
			change, before := newReportChange(c.FromDate, d.StudyDate, a.StudyDate), byDate[c.FromDate]
			change.add("maxDiameterMm", c.MaxDiameterDifferenceMm, c.Uncertainty["maxDiameterDifferenceMm"],
				percentChange(before.MaxDiameterMm, f.MaxDiameterMm, before.Uncertainty.MaxDiameterMm, f.Uncertainty.MaxDiameterMm))
			change.add("volumeMm3", c.VolumeDifferenceMm3, c.Uncertainty["volumeDifferenceMm3"],
				percentChange(before.VolumeMm3, f.VolumeMm3, before.Uncertainty.VolumeMm3, f.Uncertainty.VolumeMm3))
			change.add("coreHu", c.CoreDifferenceHu, c.Uncertainty["coreDifferenceHu"], nil)
			t.Changes = append(t.Changes, change)
		}
	}
	if !seen {
		return nil
	}
	t.fitTrends("maxDiameterMm", "volumeMm3", "coreHu")
	return t
}

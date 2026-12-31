package main

// The results of other examinations on the card of a patient.

// dicomCardResults are the results of one type of examination.
type dicomCardResults struct {
	Examination string           `json:"examination"`
	Entries     []dicomCardEvent `json:"entries"`
	// Series has the numbers of the entries by name and unit, for a chart.
	Series []dicomCardSeries `json:"series"`
}

type dicomCardSeries struct {
	Name   string           `json:"name"`
	Unit   string           `json:"unit,omitempty"`
	Points []dicomCardPoint `json:"points"`
}

type dicomCardPoint struct {
	EventRef      string   `json:"eventRef"`
	Date          string   `json:"date,omitempty"`
	DatePrecision string   `json:"datePrecision,omitempty"`
	DaysFromFirst *int     `json:"daysFromFirst,omitempty"`
	Value         float64  `json:"value"`
	Low           *float64 `json:"low,omitempty"`
	High          *float64 `json:"high,omitempty"`
	Flag          string   `json:"flag,omitempty"`
}

// results groups the results by examination, in the order of dicomExaminations.
func (h *dicomPatientHistory) results() []dicomCardResults {
	out := []dicomCardResults{}
	for _, examination := range dicomExaminations {
		group := dicomCardResults{Examination: examination, Series: []dicomCardSeries{}}
		at := map[string]int{} // place in Series by dicomResultItem.series
		for _, e := range h.entered(func(v *dicomHistoryEvent) bool {
			return v.Kind != dicomEventNote && aboutResults(v.Kind) && examinationOf(v.Kind, v.Examination, v.Test) == examination
		}) {
			group.Entries = append(group.Entries, h.cardEvent(e))
			for _, item := range e.Event.items(examination) {
				if item.Value == nil {
					continue
				}
				i, known := at[item.series]
				if !known {
					i, at[item.series] = len(group.Series), len(group.Series)
					group.Series = append(group.Series, dicomCardSeries{Name: item.Name, Unit: item.Unit})
				}
				group.Series[i].Points = append(group.Series[i].Points, dicomCardPoint{
					e.Ref, e.Date, e.DatePrecision, e.DaysFromFirst, *item.Value, item.Low, item.High, item.Flag,
				})
			}
		}
		if len(group.Entries) > 0 {
			out = append(out, group)
		}
	}
	return out
}

// items are those of a result; a laboratory value is one of its own.
func (v *dicomHistoryEvent) items(examination string) []dicomResultItem {
	if v.Kind != dicomEventLaboratory {
		return v.Items
	}
	return []dicomResultItem{{Name: v.Test, Value: v.Value, Unit: v.Unit, series: resultSeries(examination, v.Test, v.Unit)}}
}

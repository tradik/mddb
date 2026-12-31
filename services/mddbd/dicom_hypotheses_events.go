package main

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"mddb/internal/locate"
	"mddb/internal/register"
)

// The clinical events of a calculation: which are about the followed focus, and
// whether their dates say enough.

// addEvents takes over the events that say something about stones.
func (e *dicomEvidence) addEvents(events []dicomEvent, organ string, foci []dicomMaskInfo) error {
	e.Events = []dicomEvidenceEvent{}
	events = slices.DeleteFunc(slices.Clone(events), func(v dicomEvent) bool { return !slices.Contains(dicomStoneEvents, v.Kind) })
	events = events[max(0, len(events)-dicomEvidenceMaxEvents):]
	for i := range events {
		v := &events[i]
		from, to, precision := dicomEventPeriod(v.Date)
		middle := from.Add(to.Sub(from) / 2).Format(time.DateOnly)
		out := dicomEvidenceEvent{
			Key: v.Key, Date: v.Date, UsedDate: middle, DatePrecision: precision, Kind: v.Kind, ClearedConfirmedByImaging: v.ClearedConfirmedByImaging,
			Reason: e.unrelated(v, organ, foci),
		}
		if len(e.Dates) > 0 {
			out.DaysBeforeLast = derefInt(daysBetween(middle, e.Dates[len(e.Dates)-1].StudyDate), 0)
		}
		out.Used = out.Reason == ""
		e.Events = append(e.Events, out)
	}
	slices.SortStableFunc(e.Events, func(a, b dicomEvidenceEvent) int { return strings.Compare(a.UsedDate, b.UsedDate) })
	return e.checkPrecision()
}

// unrelated says why an event is not about the focus; empty when it may be.
func (e *dicomEvidence) unrelated(v *dicomEvent, organ string, foci []dicomMaskInfo) string {
	near := []string{"", organ, dicomReviewOther}
	side := dicomOrganSide(organ)
	if side != "" {
		near = append(near, string(locate.LeftKidney), string(locate.RightKidney), "kidney", "ureter")
	}
	eventSide := dicomOrganSide(v.Organ)
	if eventSide == "" {
		eventSide = v.Side
	}
	switch {
	case !slices.Contains(near, v.Organ):
		return dicomEventOtherOrgan
	case side != "" && eventSide != "" && eventSide != dicomSideBoth && eventSide != side:
		return dicomEventOtherSide
	case e.otherFocus(v.Finding, foci):
		return dicomEventOtherFocus
	}
	return ""
}

// otherFocus reports whether the event names the stored mask of a focus that lies
// elsewhere at its date.
func (e *dicomEvidence) otherFocus(key string, foci []dicomMaskInfo) bool {
	at := slices.IndexFunc(foci, func(m dicomMaskInfo) bool { return m.Key == key })
	if at < 0 {
		return false
	}
	return slices.ContainsFunc(e.Dates, func(d dicomEvidenceDate) bool {
		return d.MaskKey == foci[at].Focus.ParentMask && d.CentreMm != nil && register.Distance(*d.CentreMm, foci[at].Focus.CentreMm) > dicomFocusPickMm
	})
}

func (v *dicomEvidenceEvent) treats() bool { return v.Used && slices.Contains(dicomTreatments, v.Kind) }

// checkPrecision refuses a treatment known by month or year when a scan lies in
// that time: it decides whether the scan was made before or after. One that was
// followed by another treatment before the last scan does not matter.
func (e *dicomEvidence) checkPrecision() error {
	last := e.lastAssessed()
	if last == nil {
		return nil
	}
	latest := ""
	for i := range e.Events {
		if from, _, _ := dicomEventPeriod(e.Events[i].Date); e.Events[i].treats() && from.Format(time.DateOnly) < last.StudyDate {
			latest = max(latest, from.Format(time.DateOnly))
		}
	}
	for i := range e.Events {
		v := &e.Events[i]
		from, to, precision := dicomEventPeriod(v.Date)
		low, high := from.Format(time.DateOnly), to.Format(time.DateOnly)
		if !v.treats() || precision == dicomPrecisionDay || high < latest {
			continue
		}
		if slices.ContainsFunc(e.Dates, func(d dicomEvidenceDate) bool { return d.assessed() && d.StudyDate >= low && d.StudyDate <= high }) {
			return dicomRefusal(http.StatusUnprocessableEntity, "eventDatePrecision",
				"a treatment is entered without its day, and a scan was made in the same month or year: enter the day, to say which came first")
		}
		e.Notes = append(e.Notes, "A treatment is entered without its day. The middle of the month or year is used.")
	}
	return nil
}

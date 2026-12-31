package main

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

// The entries of a patient's history beside the studies and the decisions.

// addTexts refers to the conclusions and the approved explanations.
func (b *dicomHistoryBuilder) addTexts() {
	n := 0
	for i := range b.findings {
		doc := &b.findings[i]
		_, name, _ := strings.Cut(doc.Key, "/findings/")
		if name != dicomEntryConclusion && !strings.HasPrefix(name, dicomEntryConclusion+"-") {
			continue
		}
		n++
		b.add(dicomHistoryEntry{
			Type: dicomEntryConclusion, Ref: fmt.Sprintf("conclusion%d", n),
			Conclusion: &dicomHistoryConclusion{Key: doc.Key, StudyRef: b.refOf(first(doc.Meta[metaParent]))},
		}, dayOf(cmp.Or(doc.UpdatedAt, doc.AddedAt)))
	}
	n = 0
	for i := range b.explained {
		e := newDicomExplanation(&b.explained[i])
		if e.Status != dicomExplanationApproved {
			continue
		}
		n++
		b.add(dicomHistoryEntry{
			Type: dicomEntryExplanation, Ref: fmt.Sprintf("explanation%d", n),
			Explanation: &dicomHistoryExplanation{Key: e.Key, StudyRef: b.refOf(e.StudyKey), Language: e.Language, ApprovedBy: e.ApprovedBy},
		}, dayOf(e.ApprovedAt))
	}
}

func dayOf(seconds int64) string { return time.Unix(seconds, 0).UTC().Format(time.DateOnly) }

func eventRef(i int) string { return fmt.Sprintf("event%d", i+1) }

func (b *dicomHistoryBuilder) addEvents() {
	refs := map[string]string{}
	for i := range b.events {
		refs[b.events[i].Key] = eventRef(i)
	}
	for i := range b.events {
		v := &b.events[i]
		entry := b.add(dicomHistoryEntry{
			Type: dicomEntryEvent, Ref: eventRef(i), DatePrecision: v.DatePrecision,
			Event: &dicomHistoryEvent{
				Key: v.Key, Kind: v.Kind, Side: v.Side, Organ: v.Organ, Finding: v.Finding, FindingRef: b.findingWith(v.Finding),
				ClearedConfirmedByImaging: v.ClearedConfirmedByImaging, Test: v.Test, Value: v.Value, Unit: v.Unit, Note: v.Note, CreatedBy: v.CreatedBy,
				StudyRef: b.refOf(v.Study), EventRef: refs[v.Event], Examination: v.Examination, Items: v.inSeries(), Conclusion: v.Conclusion,
				AttachmentCount: len(v.Attachments), Attachments: v.Attachments,
			},
		}, v.Date)
		entry.day = v.firstDay()
	}
}

func (b *dicomHistoryBuilder) addCalculations() {
	for i := range b.calculated {
		h := &b.calculated[i]
		c := &dicomHistoryCalculation{
			Key: h.Key, StudyRef: b.refOf(h.StudyKey), FindingRef: b.findingAt(h.Focus.SeriesKey, h.Focus.Centre), Organ: h.Focus.Organ,
			Scenario: h.Scenario, Status: h.Result.Status, Explanations: []dicomHistoryShare{}, Outdated: h.Outdated,
			Statement: h.Result.Statement, CreatedBy: h.CreatedBy,
		}
		for _, p := range h.Result.Hypotheses {
			c.Explanations = append(c.Explanations, dicomHistoryShare{p.ID, p.Name, p.Share})
		}
		b.add(dicomHistoryEntry{Type: dicomEntryCalculation, Ref: fmt.Sprintf("calculation%d", i+1), Calculation: c}, dayOf(h.CreatedAt))
	}
}

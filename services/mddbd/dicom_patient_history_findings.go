package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"mddb/internal/register"
)

// The findings of a patient's history. A focus that a review followed has a state
// at each date the review covered, one that is only stored as a mask has the date
// of the mask, and one that is only decided about has no measurements.

// dicomDecisionKinds are the kinds of the entries of a report by those in the
// keys of decisions.
var dicomDecisionKinds = map[string]string{
	decisionFocus: "denseFocus", decisionArea: "densityArea", decisionUnusual: "unusualRegion", decisionLiver: "liverDensity",
}

func (b *dicomHistoryBuilder) newFinding(kind, organ string) *dicomHistoryFinding {
	f := dicomHistoryFinding{
		Ref: fmt.Sprintf("finding%d", len(b.out.Findings)+1), Kind: kind, Organ: organ, DecisionRefs: []string{},
		Dates: make([]dicomHistoryAtDate, len(b.timeline.Studies)),
	}
	for i := range f.Dates {
		f.Dates[i].dicomHistoryAt, f.Dates[i].State = b.at(i), dicomStateNotAnalysed
	}
	b.out.Findings = append(b.out.Findings, f)
	return &b.out.Findings[len(b.out.Findings)-1]
}

// addFollowed takes over the foci of the kept reviews: for each organ those of
// the review of its latest mask.
func (b *dicomHistoryBuilder) addFollowed(ctx context.Context) {
	latest := map[string]*dicomKeptReview{}
	for i := range b.masks {
		mask := &b.masks[i]
		kept, _ := dicomAnalyses.latest(mask.keptName(b.collection))
		review, ok := kept.(*dicomKeptReview)
		if !ok || !review.usual || review.mask.Key != mask.Key || review.mask.bits != mask.bits || !review.current(ctx, b.s, b.collection) {
			continue
		}
		if known := latest[review.organ]; known == nil || review.mask.StudyDate > known.mask.StudyDate {
			latest[review.organ] = review
		}
	}
	for _, organ := range b.out.Organs { // in order of name
		review := latest[organ.Organ]
		if review == nil {
			continue
		}
		for i := range review.histories {
			b.addHistory(organ.Organ, &review.histories[i])
		}
	}
}

func (b *dicomHistoryBuilder) addHistory(organ string, h *dicomFocusHistory) {
	f := b.newFinding(dicomDecisionKinds[decisionFocus], organ)
	for i := range h.Dates {
		at := &h.Dates[i]
		study, known := b.studyOf[at.SeriesKey]
		if !known {
			continue
		}
		d := &f.Dates[study]
		d.State, d.Reason, d.SeriesKey, d.Uncertainty = at.Classification, at.Reason, at.SeriesKey, dicomErrors{}
		if voxel, _, _, placed := at.place(); placed {
			d.Centre = &voxel
		}
		if v := at.Focus; v != nil {
			d.MaxDiameterMm, d.VolumeMm3, d.CoreHu, f.Position = &v.MaxDiameterMm, &v.VolumeMm3, &v.CoreHu, &v.Position
			d.Uncertainty["maxDiameterMm"], d.Uncertainty["volumeMm3"], d.Uncertainty["coreHu"] = v.Uncertainty.MaxDiameterMm, v.Uncertainty.VolumeMm3, v.Uncertainty.CoreHu
		}
		if p := at.Place; p != nil {
			d.PeakHu, d.Uncertainty["peakHu"] = &p.PeakHu, p.Uncertainty["peakHu"]
			if p.ExpectedFalseMarkRate != nil {
				d.FalseMarks = &p.ExpectedFalseMarkRate.Frequency
			}
		}
		d.Uncertainty.known()
		b.nameStored(f, at)
	}
}

// nameStored notes the masks the focus of a date is stored as.
func (b *dicomHistoryBuilder) nameStored(f *dicomHistoryFinding, at *dicomFocusAtDate) {
	for _, mask := range b.masks {
		if at.Focus != nil && mask.Focus != nil && mask.Focus.ParentMask == at.MaskKey && register.Distance(mask.Focus.CentreMm, at.Focus.CentreMm) < 1 {
			f.MaskKeys = append(f.MaskKeys, mask.Key)
			f.keys = append(f.keys, mask.Key)
		}
	}
}

// addFocusMasks adds the stored foci no kept review has. The server gives the
// masks of one focus at several dates the same label.
func (b *dicomHistoryBuilder) addFocusMasks() {
	byLabel := map[string]string{}
	for i := range b.masks {
		mask := &b.masks[i]
		if mask.Focus == nil || b.findingWith(mask.Key) != "" {
			continue
		}
		f := b.finding(byLabel[mask.Label])
		if f == nil {
			f = b.newFinding(dicomDecisionKinds[decisionFocus], b.organOfMask(mask.Focus.ParentMask))
			byLabel[mask.Label] = f.Ref
		}
		f.MaskKeys, f.keys, f.Position = append(f.MaskKeys, mask.Key), append(f.keys, mask.Key), &mask.Focus.Position
		d := &f.Dates[b.studyOf[mask.SeriesKey]]
		d.State, d.SeriesKey, d.MaxDiameterMm, d.VolumeMm3, d.CoreHu = dicomClassDetected, mask.SeriesKey, &mask.Focus.MaxDiameterMm, mask.VolumeMm3, &mask.Focus.CoreHu
		d.Uncertainty = dicomErrors{"maxDiameterMm": mask.Errors.maxDiameterMm, "volumeMm3": mask.Errors.volumeMm3}
		d.Uncertainty.known()
		if b.stale[mask.Key] {
			d.State = dicomStateStale
		}
	}
}

func (b *dicomHistoryBuilder) organOfMask(key string) string {
	at := slices.IndexFunc(b.masks, func(m dicomMaskInfo) bool { return m.Key == key })
	if at < 0 {
		return ""
	}
	return dicomOrganOf("", &b.masks[at])
}

// addDecisions adds what the clinician decided, each to its finding.
func (b *dicomHistoryBuilder) addDecisions() {
	for i, made := range b.decisions.list {
		seriesKey, name, _ := strings.Cut(made.key, "/findings/")
		kind := decisionLiver
		if name != decisionLiver {
			kind, _, _ = strings.Cut(name, "-")
		}
		ref := ""
		if kind == decisionFocus {
			ref = b.findingAtEnd(seriesKey, name)
		}
		if ref == "" {
			ref = b.newFinding(dicomDecisionKinds[kind], "").Ref
		}
		f := b.finding(ref)
		status := "rejected"
		if made.confirmed {
			status = "confirmed"
		}
		entry := b.add(dicomHistoryEntry{
			Type: dicomEntryDecision, Ref: fmt.Sprintf("decision%d", i+1),
			Decision: &dicomHistoryDecision{Key: made.key, Status: status, StudyRef: b.refOf(seriesKey), FindingRef: ref, DecidedBy: made.by},
		}, made.at[:len("2006-01-02")])
		f.DecisionRefs, f.keys = append(f.DecisionRefs, entry.Ref), append(f.keys, made.key)
	}
}

func (b *dicomHistoryBuilder) finding(ref string) *dicomHistoryFinding {
	at := slices.IndexFunc(b.out.Findings, func(f dicomHistoryFinding) bool { return f.Ref == ref })
	if at < 0 {
		return nil
	}
	return &b.out.Findings[at]
}

// findingWith names the finding a key belongs to, empty for none.
func (b *dicomHistoryBuilder) findingWith(key string) string {
	for i := range b.out.Findings {
		if slices.Contains(b.out.Findings[i].keys, key) {
			return b.out.Findings[i].Ref
		}
	}
	return ""
}

// findingAtEnd names the finding whose centre in a series a decision ends with.
func (b *dicomHistoryBuilder) findingAtEnd(seriesKey, name string) string {
	return b.findingWhere(seriesKey, func(c dicomSeed) bool { return strings.HasSuffix(name, centrePlace(c)) })
}

func (b *dicomHistoryBuilder) findingAt(seriesKey string, centre dicomSeed) string {
	return b.findingWhere(seriesKey, func(c dicomSeed) bool { return c == centre })
}

func (b *dicomHistoryBuilder) findingWhere(seriesKey string, here func(dicomSeed) bool) string {
	for i := range b.out.Findings {
		for _, d := range b.out.Findings[i].Dates {
			if d.SeriesKey == seriesKey && d.Centre != nil && here(*d.Centre) {
				return b.out.Findings[i].Ref
			}
		}
	}
	return ""
}

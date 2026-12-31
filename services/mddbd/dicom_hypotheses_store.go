package main

import (
	"context"
	"slices"
	"strings"
	"time"

	"mddb/internal/hypotheses"
	json "mddb/internal/jsonx"
	"mddb/internal/storage"
)

// Stored calculations, {studyKey}/hypotheses/{id} under the study of the last
// scan that went into them. The metadata has the inputs, the text of the document
// the result as it was. The text can be changed by an ordinary write, as that of
// every document; a digest tells, and then the result is worked out again.

const dicomHypothesesPart = "/hypotheses/"

// Why a stored calculation is out of date.
const (
	dicomOutdatedMask   = "mask"      // the outline of the organ was changed or deleted
	dicomOutdatedScan   = "laterScan" // there is an outline of a later date
	dicomOutdatedEvents = "events"    // the events are not the ones it was made with
)

type dicomHypothesisRecord struct {
	CreatedBy string              `json:"createdBy,omitempty"`
	CreatedAt int64               `json:"createdAt"`
	Scenario  string              `json:"scenario"`
	Focus     dicomFollowedFocus  `json:"focus"`
	Evidence  dicomEvidence       `json:"evidence"`
	Settings  hypotheses.Settings `json:"settings"`
	// MaskBits names the version of the reviewed mask.
	MaskBits string `json:"maskBits"`
	Digest   string `json:"digest"`
}

// dicomHypothesisSaved names a stored calculation.
type dicomHypothesisSaved struct {
	Key      string `json:"key"`
	StudyKey string `json:"studyKey"`
	// CreatedBy is a user name, absent on a server without authentication;
	// CreatedAt is in Unix seconds.
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

// dicomStoredHypothesis is a stored calculation in a list.
type dicomStoredHypothesis struct {
	dicomHypothesisSaved

	Scenario string              `json:"scenario"`
	Focus    dicomFollowedFocus  `json:"focus"`
	Evidence dicomEvidence       `json:"evidence"`
	Settings hypotheses.Settings `json:"settings"`
	Result   *hypotheses.Result  `json:"result"`
	// Outdated says what changed since: mask, laterScan or events.
	Outdated []string `json:"outdated"`
	// Recalculated: the stored result was altered, and this one comes from the
	// stored inputs.
	Recalculated bool `json:"recalculated"`
}

// storeHypothesis keeps a calculation under the study of its last scan.
func (s *Server) storeHypothesis(ctx context.Context, collection string, a *dicomHypothesesAnswer, k *dicomKeptReview) (*dicomHypothesisSaved, error) {
	series := k.mask.SeriesKey
	if n := len(a.Evidence.Dates); n > 0 {
		last, err := s.loadDicomKindDoc(ctx, collection, a.Evidence.Dates[n-1].MaskKey, dicomKindMask, errDicomMaskChanged)
		if err != nil {
			return nil, err
		}
		series = first(last.Meta[metaParent])
	}
	study, err := s.studyOfSeries(ctx, collection, series)
	if err != nil {
		return nil, err
	}
	content, _ := json.Marshal(a.Result) // numbers and strings: always encodes
	record := &dicomHypothesisRecord{
		CreatedBy: s.dicomActor(ctx), CreatedAt: time.Now().Unix(), Scenario: a.Result.Scenario, Focus: a.Focus, Evidence: a.Evidence,
		Settings: a.Settings, MaskBits: k.mask.bits, Digest: explanationDigest(string(content)),
	}
	m := dicomMeta{metaKind: {dicomKindHypothesis}, metaParent: {study.Key}}
	for _, key := range []string{dicomMetaStudyUID, dicomMetaStudyDate} {
		m.set(key, dicomMeta(study.Meta).text(key))
	}
	doc, err := s.putClinicalRecord(collection, study, study.Key+dicomHypothesesPart+newDescriptionID(), m, record, string(content), writeCondition{IfAbsent: true})
	if err != nil {
		return nil, err
	}
	return new(record.saved(doc)), nil
}

func (r *dicomHypothesisRecord) saved(doc *storage.Doc) dicomHypothesisSaved {
	return dicomHypothesisSaved{doc.Key, dicomMeta(doc.Meta).text(metaParent), r.CreatedBy, r.CreatedAt}
}

// hypothesesOf returns the calculations stored about a subject, the oldest
// first.
func (s *Server) hypothesesOf(collection, subjectID string) ([]dicomStoredHypothesis, error) {
	docs, err := s.dicomDocsByMeta(collection, dicomKindHypothesis, map[string][]string{dicomMetaSubjectID: {subjectID}})
	if err != nil {
		return nil, errDicomDocumentRead
	}
	out := make([]dicomStoredHypothesis, 0, len(docs))
	if len(docs) == 0 {
		return out, nil
	}
	now, err := s.stateOfSubject(collection, subjectID)
	if err != nil {
		return nil, err
	}
	for i := range docs {
		h, err := now.read(&docs[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	slices.SortFunc(out, func(a, b dicomStoredHypothesis) int { return strings.Compare(a.Key, b.Key) }) // a key starts with its study, then the time
	slices.SortStableFunc(out, func(a, b dicomStoredHypothesis) int { return int(a.CreatedAt - b.CreatedAt) })
	return out, nil
}

// dicomSubjectState is what is stored about a subject now. A calculation is made
// from it, and a stored one is held against it.
type dicomSubjectState struct {
	masks  []dicomMaskInfo
	foci   []dicomMaskInfo
	events []dicomEvent
}

func (s *Server) stateOfSubject(collection, subjectID string) (*dicomSubjectState, error) {
	docs, err := s.dicomDocsByMeta(collection, dicomKindMask, map[string][]string{dicomMetaSubjectID: {subjectID}})
	if err != nil {
		return nil, errDicomDocumentRead
	}
	now := &dicomSubjectState{masks: finishedDicomMasks(docs)}
	for i := range now.masks {
		if now.masks[i].Focus != nil {
			now.foci = append(now.foci, now.masks[i])
		}
	}
	now.events, err = s.eventsOf(collection, subjectID)
	return now, err
}

func (n *dicomSubjectState) read(doc *storage.Doc) (*dicomStoredHypothesis, error) {
	record := &dicomHypothesisRecord{}
	if err := readClinicalRecord(doc, record); err != nil {
		return nil, err
	}
	h := &dicomStoredHypothesis{
		dicomHypothesisSaved: record.saved(doc), Scenario: record.Scenario, Focus: record.Focus, Evidence: record.Evidence, Settings: record.Settings,
		Result: &hypotheses.Result{}, Outdated: n.outdated(record),
	}
	if record.Digest == explanationDigest(doc.ContentMD) && json.Unmarshal([]byte(doc.ContentMD), h.Result) == nil {
		return h, nil
	}
	scenario, err := dicomScenario(record.Scenario)
	if err != nil {
		return nil, errDicomDocumentRead
	}
	h.Recalculated = true
	h.Result, err = weighHypotheses(scenario, &record.Evidence, record.Settings)
	return h, err
}

// laterMask reports whether there is an outline with the same label after a date.
func (n *dicomSubjectState) laterMask(label, date string) bool {
	return slices.ContainsFunc(n.masks, func(m dicomMaskInfo) bool { return m.Label == label && m.StudyDate > date })
}

// outdated says what changed since a calculation was made.
func (n *dicomSubjectState) outdated(r *dicomHypothesisRecord) []string {
	out := []string{}
	at := slices.IndexFunc(n.masks, func(m dicomMaskInfo) bool { return m.Key == r.Focus.Mask })
	if at < 0 || n.masks[at].bits != r.MaskBits {
		out = append(out, dicomOutdatedMask)
	}
	last := ""
	if count := len(r.Evidence.Dates); count > 0 {
		last = r.Evidence.Dates[count-1].StudyDate
	}
	if at >= 0 && n.laterMask(n.masks[at].Label, last) {
		out = append(out, dicomOutdatedScan)
	}
	current := dicomEvidence{Dates: r.Evidence.Dates}
	if err := current.addEvents(n.events, r.Focus.Organ, n.foci); err != nil || !slices.Equal(current.Events, r.Evidence.Events) {
		out = append(out, dicomOutdatedEvents)
	}
	return out
}

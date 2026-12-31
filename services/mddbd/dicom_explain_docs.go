package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	json "mddb/internal/jsonx"
	"mddb/internal/storage"
)

// The documents of an explanation: {studyKey}/explanations/{id} is the draft of
// the model, which stays as it was, and the same key with /approved the text a
// clinician released. The metadata of both belongs to the module
// (dicom_owned.go). Their text can be changed by an ordinary write, as that of
// every document; a digest tells, and such a text counts as approved by nobody.

const (
	dicomExplanationDraft    = "draft"
	dicomExplanationApproved = "approved"
	// dicomExplanationAltered: the text is not the one that was stored with the
	// status.
	dicomExplanationAltered = "altered"

	dicomExplanationsPart = "/explanations/"
	dicomApprovedPart     = "/approved"

	// dicomExplainDisclaimer accompanies every explanation, and
	// dicomExplainNotice the ones a patient must not get.
	dicomExplainDisclaimer = "Written with a language model from the results of your study and checked by your clinician. " +
		"It does not replace a conversation with them."
	dicomExplainNotice = "This text is not approved. Do not give it to the patient before a clinician has checked and approved it."

	// dicomSentMark separates the draft from what was sent. What follows is one
	// line of JSON, so its last occurrence is the right one.
	dicomSentMark = "\n\nSent to the model:\n"
)

// dicomExplainSent is what the model got, to the letter.
type dicomExplainSent struct {
	Instructions string `json:"instructions"`
	Message      string `json:"message"`
}

type dicomExplainResponse struct {
	Explanation dicomExplanation `json:"explanation"`
	// NotIncluded are the keys of the confirmed findings the model was not told
	// of; null when a draft is approved.
	NotIncluded []string `json:"notIncluded,omitempty"`
}

// dicomExplanation is a draft or an approved text.
type dicomExplanation struct {
	Key      string `json:"key"`
	StudyKey string `json:"studyKey"`
	// Status is draft, approved or altered.
	Status       string `json:"status"`
	Text         string `json:"text"`
	Language     string `json:"language"`
	ReadingLevel string `json:"readingLevel"`
	Model        string `json:"model"`
	// CreatedAt and ApprovedAt are in Unix seconds.
	CreatedAt int64 `json:"createdAt"`
	// DraftKey, ApprovedBy and ApprovedAt are those of an approved text.
	DraftKey   string `json:"draftKey,omitempty"`
	ApprovedBy string `json:"approvedBy,omitempty"`
	ApprovedAt int64  `json:"approvedAt,omitempty"`
	// Sent is what the model got; of a draft only.
	Sent       *dicomExplainSent `json:"sent,omitempty"`
	Disclaimer string            `json:"disclaimer"`
	// Notice is absent for an approved text.
	Notice string `json:"notice,omitempty"`
}

func explanationDigest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// loadDicomStudyDoc loads the document of a study and notes its subject for the
// audit log.
func (s *Server) loadDicomStudyDoc(ctx context.Context, collection, key string) (*storage.Doc, error) {
	return s.loadDicomKindDoc(ctx, collection, key, dicomKindStudy, errDicomNoStudy)
}

func (s *Server) loadDicomKindDoc(ctx context.Context, collection, key, kind string, missing error) (*storage.Doc, error) {
	doc, err := s.loadDocByRef(collection, key, dicomDocumentLang)
	if errors.Is(err, errDocNotFound) || err == nil && first(doc.Meta[metaKind]) != kind {
		return nil, missing
	}
	if err != nil {
		return nil, errDicomDocumentRead
	}
	noteDicomSubject(ctx, doc)
	return doc, nil
}

// storeDicomExplanation stores a draft under its study.
func (s *Server) storeDicomExplanation(ctx context.Context, req *dicomExplainRequest, model, text string, sent *dicomExplainSent, notIncluded []string) (*dicomExplainResponse, error) {
	line, _ := json.Marshal(sent) // text: always encodes
	m := dicomMeta{}
	m.set(dicomMetaDescribeModel, model)
	m.set(dicomMetaTextLanguage, req.Language)
	m.set(dicomMetaReadingLevel, req.ReadingLevel)
	key := req.Key + dicomExplanationsPart + newDescriptionID()
	stored, err := s.putExplanation(ctx, req.Collection, req.Key, key, dicomExplanationDraft, m, text+dicomSentMark+string(line))
	if err != nil {
		return nil, err
	}
	return &dicomExplainResponse{Explanation: newDicomExplanation(stored), NotIncluded: notIncluded}, nil
}

// putExplanation writes a document under a study, which may have been deleted
// meanwhile.
func (s *Server) putExplanation(ctx context.Context, collection, studyKey, key, status string, m dicomMeta, content string) (*storage.Doc, error) {
	study, err := s.loadDicomStudyDoc(ctx, collection, studyKey)
	if err != nil {
		return nil, err
	}
	m.set(metaKind, dicomKindExplanation)
	m.set(metaParent, study.Key)
	for _, k := range []string{dicomMetaSubjectID, dicomMetaStudyUID, dicomMetaStudyDate} {
		m.set(k, dicomMeta(study.Meta).text(k))
	}
	m.set(dicomMetaExplanationStatus, status)
	m.set(dicomMetaExplanationDigest, explanationDigest(content))
	m.set(dicomMetaDisclaimer, dicomExplainDisclaimer)
	doc, _, err := s.dicomChildWriter(collection, study).putDocument(key, m, content, true, writeCondition{})
	if err == nil {
		err = s.dropDicomOrphan(collection, study.Key, key)
	}
	if errors.Is(err, errDicomNoSeries) {
		return nil, errDicomNoStudy
	}
	if err != nil {
		return nil, dicomMaskStoreError(err)
	}
	return &doc, nil
}

// newDicomExplanation reads an explanation document.
func newDicomExplanation(doc *storage.Doc) dicomExplanation {
	m := dicomMeta(doc.Meta)
	e := dicomExplanation{
		Key: doc.Key, StudyKey: m.text(metaParent), Status: m.text(dicomMetaExplanationStatus), Text: doc.ContentMD,
		Language: m.text(dicomMetaTextLanguage), ReadingLevel: m.text(dicomMetaReadingLevel), Model: m.text(dicomMetaDescribeModel),
		CreatedAt: doc.AddedAt, Disclaimer: dicomExplainDisclaimer, Notice: dicomExplainNotice, ApprovedBy: m.text(dicomMetaApprovedBy),
	}
	e.ApprovedAt, _ = strconv.ParseInt(m.text(dicomMetaApprovedAt), 10, 64) // 0 for a draft
	if m.text(dicomMetaExplanationDigest) != explanationDigest(doc.ContentMD) {
		e.Status = dicomExplanationAltered
	}
	if draft, approved := strings.CutSuffix(doc.Key, dicomApprovedPart); approved {
		e.DraftKey = draft
	} else if at := strings.LastIndex(doc.ContentMD, dicomSentMark); at >= 0 {
		sent := &dicomExplainSent{}
		if json.Unmarshal([]byte(doc.ContentMD[at+len(dicomSentMark):]), sent) == nil {
			e.Text, e.Sent = doc.ContentMD[:at], sent
		}
	}
	if e.Status == dicomExplanationApproved {
		e.Notice = ""
	}
	return e
}

// dicomApprove stores the text a clinician releases. The draft stays, and an
// earlier approved text stays in the history of the document.
func (s *Server) dicomApprove(ctx context.Context, req *dicomApproveRequest) (*dicomExplainResponse, error) {
	by := s.dicomActor(ctx)
	if !s.authOn() || by == "" {
		return nil, errDicomApproveNoAuth
	}
	draft, err := s.loadDicomKindDoc(ctx, req.Collection, req.Key, dicomKindExplanation, errDicomNoExplanation)
	if err != nil {
		return nil, err
	}
	of := dicomMeta(draft.Meta)
	if of.text(dicomMetaExplanationStatus) != dicomExplanationDraft {
		return nil, errDicomNoExplanation
	}
	m := dicomMeta{}
	for _, key := range []string{dicomMetaDescribeModel, dicomMetaTextLanguage, dicomMetaReadingLevel} {
		m.set(key, of.text(key))
	}
	m.set(dicomMetaApprovedBy, by)
	m.set(dicomMetaApprovedAt, strconv.FormatInt(time.Now().Unix(), 10))
	stored, err := s.putExplanation(ctx, req.Collection, of.text(metaParent), draft.Key+dicomApprovedPart, dicomExplanationApproved, m, req.Text)
	if err != nil {
		return nil, err
	}
	return &dicomExplainResponse{Explanation: newDicomExplanation(stored)}, nil
}

// dicomExplanations lists the explanations of a study, oldest first. Who may
// only read the collection gets the approved ones.
func (s *Server) dicomExplanations(ctx context.Context, req *dicomExplanationsRequest) ([]dicomExplanation, error) {
	study, err := s.loadDicomStudyDoc(ctx, req.Collection, req.Key)
	if err != nil {
		return nil, err
	}
	docs, err := s.dicomChildDocs(ctx, req.Collection, dicomKindExplanation, []storage.Doc{*study})
	if err != nil {
		return nil, cmp.Or(ctx.Err(), errDicomDocumentRead)
	}
	all, list := s.mayDicom(ctx, ruleWrite, req.Collection), []dicomExplanation{}
	for i := range docs {
		if e := newDicomExplanation(&docs[i]); all || e.Status == dicomExplanationApproved {
			list = append(list, e)
		}
	}
	slices.SortStableFunc(list, func(a, b dicomExplanation) int { return cmp.Compare(a.Key, b.Key) })
	return list, nil
}

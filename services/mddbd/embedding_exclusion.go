package main

import (
	"slices"

	"mddb/internal/storage"
)

// Which documents reach the embedding provider. The provider is usually a
// service outside the server, and what the dicom module stores is about a
// person, so its documents stay here unless MDDB_DICOM_EMBED says otherwise.
//
// The rule looks at the document alone: findings are written with the
// ordinary add, and a document keeps its kind when the module is switched
// off, so neither the write path nor the module's state may decide.

// The values of meta.kind that mark a document of the dicom module.
const (
	dicomKindStudy   = "dicomStudy"
	dicomKindSeries  = "dicomSeries"
	dicomKindFinding = "dicomFinding"
	dicomKindMask    = "dicomMask"
	// dicomKindDescription is what a language model wrote about images of a
	// series (dicom_describe.go).
	dicomKindDescription = "dicomDescription"
	// dicomKindExplanation is a text for the patient about a study.
	dicomKindExplanation = "dicomExplanation"
	// dicomKindEvent is a clinical event a clinician entered, and
	// dicomKindHypothesis a stored comparison of explanations.
	dicomKindEvent      = "dicomEvent"
	dicomKindHypothesis = "dicomHypothesis"
	// dicomKindFact is a fact about a patient a clinician entered.
	dicomKindFact = "dicomFact"
	// dicomKindAttachment is a file added to an event (dicom_attachments.go).
	dicomKindAttachment = "dicomAttachment"
	// dicomKindAnalysis is a result of measuring the spine, the aorta, the body, the wall, the bowel, the vessels,
	// the appendix or the attachments of tendons in a series (dicom_analysis_saved.go).
	dicomKindAnalysis = "dicomAnalysis"
	// dicomKindFile is the text the dcm converter made of one file, stored as
	// an ordinary document (a mail attachment, a synced source).
	dicomKindFile = "dicomFile"
)

var dicomKinds = []string{dicomKindStudy, dicomKindSeries, dicomKindFinding, dicomKindMask, dicomKindDescription, dicomKindExplanation, dicomKindEvent, dicomKindHypothesis, dicomKindFact, dicomKindAttachment, dicomKindAnalysis, dicomKindFile}

// providerExcludedKinds are the values of meta.kind whose documents may not be
// sent to a provider, none when the operator allows it. ListFeatures and
// GET /v1/features give it to clients that send what they find to a model:
// mddb-chat leaves these documents out of its searches.
func (s *Server) providerExcludedKinds() []string {
	if s.Dicom.Embed {
		return nil
	}
	return dicomKinds
}

// mayEmbed reports whether a document may be sent to the embedding provider.
func (s *Server) mayEmbed(doc *storage.Doc) bool {
	excluded := s.providerExcludedKinds()
	return !slices.ContainsFunc(doc.Meta[metaKind], func(kind string) bool { return slices.Contains(excluded, kind) })
}

// embeddingInput is what of a document is embedded.
type embeddingInput struct {
	ContentMD string
	Summary   string // RAG-009
	Image     bool   // RAG-010: its picture too
}

// embeddingInputOf is the one place that decides it, for writes and reindex
// alike. A document that may not be embedded has nothing to embed, which the
// worker treats as emptied content: vectors it had are removed.
func (s *Server) embeddingInputOf(doc *storage.Doc) embeddingInput {
	if !s.mayEmbed(doc) {
		return embeddingInput{}
	}
	return embeddingInput{ContentMD: doc.ContentMD, Summary: documentSummary(doc), Image: isImageDoc(doc)}
}

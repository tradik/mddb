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
	// dicomKindFile is the text the dcm converter made of one file, stored as
	// an ordinary document (a mail attachment, a synced source).
	dicomKindFile = "dicomFile"
)

var dicomKinds = []string{dicomKindStudy, dicomKindSeries, dicomKindFinding, dicomKindFile}

// mayEmbed reports whether a document may be sent to the embedding provider.
func (s *Server) mayEmbed(doc *storage.Doc) bool {
	return s.Dicom.Embed || !slices.ContainsFunc(doc.Meta[metaKind], func(kind string) bool {
		return slices.Contains(dicomKinds, kind)
	})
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

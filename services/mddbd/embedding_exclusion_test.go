package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/storage"
)

// embedServer is a server whose provider counts what it is sent.
func embedServer(t *testing.T, embed bool) (*Server, *colourProvider) {
	t.Helper()
	s, cleanup := newHandlerTestServer(t)
	p := &colourProvider{}
	s.Dicom.Embed, s.Embedding = embed, p
	s.startEmbeddingWorker(p)
	t.Cleanup(func() { s.EmbeddingWorker.Stop(); cleanup() })
	return s, p
}

func TestMayEmbed(t *testing.T) {
	s := &Server{}
	for _, tc := range []struct {
		kinds []string
		want  bool
	}{
		{nil, true}, {[]string{"doc"}, true}, {[]string{kindImage}, true},
		{[]string{"dicomStudy"}, false}, {[]string{"dicomSeries"}, false}, {[]string{"dicomFinding"}, false}, {[]string{"dicomFile"}, false}, {[]string{"dicomMask"}, false}, {[]string{"dicomDescription"}, false},
		{[]string{kindImage, "dicomFinding"}, false},
	} {
		doc := &storage.Doc{ContentMD: "x", Meta: map[string][]string{metaKind: tc.kinds}}
		s.Dicom.Embed = false
		if got := s.mayEmbed(doc); got != tc.want {
			t.Errorf("%v: %v", tc.kinds, got)
		}
		s.Dicom.Embed = true
		if !s.mayEmbed(doc) {
			t.Errorf("%v with MDDB_DICOM_EMBED", tc.kinds)
		}
	}
}

// Every way to write a document obeys the rule: with MDDB_DICOM_EMBED off the
// provider is not called for a finding, its summary or its picture; with it
// on, and for any other document, it is.
func TestDicomDocumentsAreNotEmbedded(t *testing.T) {
	rest := func(method, path, body string) func(*testing.T, *Server, string) {
		return func(t *testing.T, s *Server, kind string) {
			t.Helper()
			rec := owuiCall(s, nil, method, path, strings.NewReader(fmt.Sprintf(body, kind)), nil)
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"errors":[`) {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
			}
		}
	}
	writes := map[string]func(*testing.T, *Server, string){
		"add":    rest(http.MethodPost, "/v1/add", `{"collection":"c","key":"k","lang":"en","contentMd":"red","meta":{"kind":[%q],"summary":["blue"]}}`),
		"batch":  rest(http.MethodPost, "/v1/add-batch", `{"collection":"c","documents":[{"key":"k","lang":"en","contentMd":"red","meta":{"kind":[%q]}}]}`),
		"ingest": rest(http.MethodPost, "/v1/ingest", `{"collection":"c","documents":[{"key":"k","lang":"en","contentMd":"red","meta":{"kind":[%q]}}]}`),
		"MCP": func(t *testing.T, s *Server, kind string) {
			if res := mcpCall(s, "add_document", map[string]any{"collection": "c", "key": "k", "lang": "en", "content_md": "red",
				"meta": map[string]any{"kind": []any{kind}}}); res["isError"] == true {
				t.Fatal(res)
			}
		},
		"update": func(t *testing.T, s *Server, kind string) {
			// The document exists unembedded, then its content changes.
			s.EmbeddingWorker.Stop()
			worker := s.EmbeddingWorker
			s.EmbeddingWorker = nil
			addTestDoc(t, s, "c", "k", "en", "green", map[string][]string{metaKind: {kind}})
			s.startEmbeddingWorker(worker.provider)
			rest(http.MethodPatch, "/v1/update", `{"collection":"c","key":"k","lang":"en","contentMd":"red","meta":{"kind":[%q]}}`)(t, s, kind)
		},
		"picture": func(t *testing.T, s *Server, kind string) {
			d := convertedDoc{Key: "k", Image: &extractedImage{Data: solidPNG(20, 20, fixtureBlue)}}
			if err := s.withImageBytes("c", "en", d, func() error {
				_, _, err := s.addDocument("c", "k", "en", map[string][]string{metaKind: {kindImage, kind}}, "red", 0, true)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		},
		"module": func(t *testing.T, s *Server, kind string) {
			addTestDoc(t, s, "c", "k", "en", "red", map[string][]string{metaKind: {kind}})
		},
		"reindex": func(t *testing.T, s *Server, kind string) {
			worker := s.EmbeddingWorker
			s.EmbeddingWorker = nil
			addTestDoc(t, s, "c", "k", "en", "red", map[string][]string{metaKind: {kind}, summaryMetaKey: {"blue"}})
			s.EmbeddingWorker = worker
			res, err := s.reindexVectors(context.Background(), "c", true, nil)
			if err != nil || res.Total != 1 || res.Failed != 0 || res.Embedded+res.Skipped != 1 {
				t.Fatalf("%+v %v", res, err)
			}
		},
	}
	for name, write := range writes {
		for _, tc := range []struct {
			kind  string
			embed bool
			want  bool
		}{{dicomKindFinding, false, false}, {dicomKindStudy, false, false}, {dicomKindSeries, true, true}, {dicomKindMask, false, false}, {dicomKindDescription, false, false}, {dicomKindFile, false, false}, {dicomKindFinding, true, true}, {"note", false, true}} {
			// Only the module writes its own kinds; the ways that start from a
			// document it wrote take them too.
			if hasKind(map[string][]string{metaKind: {tc.kind}}, dicomModuleKinds) && !slices.Contains([]string{"module", "update", "reindex"}, name) {
				continue
			}
			t.Run(fmt.Sprintf("%s/%s/embed=%v", name, tc.kind, tc.embed), func(t *testing.T) {
				s, p := embedServer(t, tc.embed)
				write(t, s, tc.kind)
				waitFor(t, "the queue", func() bool { return s.IndexingStatus("c").PendingEmbeddings == 0 })
				if got := p.textCalls.Load() > 0; got != tc.want {
					t.Errorf("%d texts sent", p.textCalls.Load())
				}
				if got := p.imageCalls.Load() > 0; got != (tc.want && name == "picture") {
					t.Errorf("%d pictures sent", p.imageCalls.Load())
				}
				doc, err := s.loadDocByRef("c", "k", "en")
				if err != nil || !slices.Contains(doc.Meta[metaKind], tc.kind) || doc.ContentMD != "red" {
					t.Fatalf("stored: %+v %v", doc, err)
				}
				if got := s.writeIndexing(*doc) != nil; got != tc.want {
					t.Errorf("embeddingQueued: %v", got)
				}
			})
		}
	}
}

// A document that becomes a finding loses the vectors of what it was.
func TestDicomKindRemovesVectors(t *testing.T) {
	s, _ := embedServer(t, false)
	doc := addTestDoc(t, s, "c", "k", "en", "red", nil)
	waitForEmbedding(t, s, "c", doc.ID)
	addTestDoc(t, s, "c", "k", "en", "red", map[string][]string{metaKind: {dicomKindFinding}})
	waitFor(t, "the vector to go", func() bool { return s.VectorIndex.GetVector("c", doc.ID+"#0") == nil })
}

// Classification embeds a stored document that has no vector yet.
func TestClassifyDoesNotSendDicomDocuments(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	p := &colourProvider{}
	s.Embedding = p
	addTestDoc(t, s, "c", "k", "en", "red", map[string][]string{metaKind: {dicomKindFinding}})
	classify := func() error {
		_, err := s.classifyDocument(context.Background(), "c", "k", "en", "", []string{"red", "blue"}, 0, false, 0)
		return err
	}
	if err := classify(); err == nil || !strings.Contains(err.Error(), "MDDB_DICOM_EMBED") || p.textCalls.Load() != 0 {
		t.Errorf("%v, %d calls", err, p.textCalls.Load())
	}
	s.Dicom.Embed = true
	if err := classify(); err != nil {
		t.Error(err)
	}
}

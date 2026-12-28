package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "mddb/internal/jsonx"

	"mddb/proto"
)

// searchTextBody indexes body as the only document of a collection and runs
// one /v1/fts request against it.
func searchTextBody(t *testing.T, body string, req map[string]any) FTSSearchResponse {
	t.Helper()
	s, cleanup := newTestServerWithFTS(t)
	defer cleanup()
	_, processed, err := s.processBatchWithDocs(t.Context(), "texts", []*proto.BatchDocument{{
		Key: "doc", Lang: "en", ContentMd: body}})
	if err != nil {
		t.Fatal(err)
	}
	s.firePostBatchHooks("texts", processed, postBatchOptions{})

	req["collection"] = "texts"
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.handleFTS(w, httptest.NewRequest(http.MethodPost, "/v1/fts", strings.NewReader(string(raw))))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp FTSSearchResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

// A few letters are longer in lowercase ("Ⱥ"). They moved the match out of
// the document and the request ended in a panic instead of an answer.
func TestFTSHighlightSurvivesLengthChangingLetters(t *testing.T) {
	resp := searchTextBody(t, "\u023a\u023a\u023a\u023a\u023a graph",
		map[string]any{"query": "graph", "highlight": true})
	if len(resp.Results) != 1 || len(resp.Results[0].Highlights) != 1 {
		t.Fatalf("got %+v", resp.Results)
	}
	if got := resp.Results[0].Highlights[0].Fragment; !strings.HasSuffix(got, " <mark>graph</mark>") {
		t.Errorf("fragment = %q", got)
	}
}

// A stop word is not indexed, but it holds its place in the text: a phrase
// copied from a document has to find that document.
func TestFTSPhraseWithStopWords(t *testing.T) {
	const body = "A survey of the state of the art in document search."
	cases := map[string]int{
		`"state of the art"`:             1,
		`"the state of the art in"`:      1,
		`"survey of the state"`:          1,
		`"document search"`:              1,
		`"state art"`:                    0,
		`"state of art"`:                 0,
		`"art of the state"`:             0,
		`"state of the art" AND survey`:  1,
		`"state of the art" NOT survey`:  0,
		`survey AND "state of document"`: 0,
	}
	for query, want := range cases {
		t.Run(query, func(t *testing.T) {
			resp := searchTextBody(t, body, map[string]any{"query": query})
			if len(resp.Results) != want {
				t.Errorf("%s: %d results, want %d", query, len(resp.Results), want)
			}
		})
	}
}

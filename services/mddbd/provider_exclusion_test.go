package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
	"mddb/proto"
)

// A client that sends what it finds to a model, as mddb-chat does, asks
// ListFeatures which kinds it has to leave out and excludes them from its
// search: no search of any type then returns a document of the dicom module,
// and every other document is returned as before.
func TestSearchLeavesOutWhatMayNotReachAProvider(t *testing.T) {
	s, _ := embedServer(t, true) // so that the vector index holds all of them
	s.VectorIndex.SetReady()
	g := &GRPCServer{server: s}
	for _, kind := range append([]string{"", "note"}, dicomKinds...) {
		meta := map[string][]string{"tag": {"x"}}
		if kind != "" {
			meta[metaKind] = []string{kind}
		}
		addTestDoc(t, s, "docs", "k-"+kind, "en", "red wombat", meta)
	}
	waitIndexed(t, s, "docs")

	search := map[string]func(map[string]*proto.MetaCondition) (keys []string, err error){
		"hybrid": func(f map[string]*proto.MetaCondition) (keys []string, err error) {
			res, err := g.HybridSearch(t.Context(), &proto.HybridSearchRequest{Collection: "docs", Query: "red wombat", TopK: 20, IncludeContent: true, Filter: f})
			for _, r := range res.GetResults() {
				keys = append(keys, r.Document.Key)
			}
			return keys, err
		},
		"vector": func(f map[string]*proto.MetaCondition) (keys []string, err error) {
			res, err := g.VectorSearch(t.Context(), &proto.VectorSearchRequest{Collection: "docs", Query: "red wombat", TopK: 20, IncludeContent: true, Filter: f})
			for _, r := range res.GetResults() {
				keys = append(keys, r.Document.Key)
			}
			return keys, err
		},
		"fts": func(f map[string]*proto.MetaCondition) (keys []string, err error) {
			res, err := g.FTS(t.Context(), &proto.FTSRequest{Collection: "docs", Query: "red wombat", Limit: 20, Filter: f})
			for _, r := range res.GetResults() {
				keys = append(keys, r.Document.Key)
				// mddb-chat checks the kind once more, on the document.
				if kind := strings.TrimPrefix(r.Document.Key, "k-"); kind != "" && r.Document.Meta[metaKind].GetValues()[0] != kind {
					t.Errorf("%s came without its kind", r.Document.Key)
				}
			}
			return keys, err
		},
	}
	for _, allowed := range []bool{true, false} {
		s.Dicom.Embed = allowed
		features, err := g.ListFeatures(t.Context(), &proto.ListFeaturesRequest{})
		if err != nil {
			t.Fatal(err)
		}
		kinds, want := features.GetProviderExcludedKinds(), []string{"k-", "k-note"}
		if allowed {
			for _, kind := range dicomKinds {
				want = append(want, "k-"+kind)
			}
			if len(kinds) != 0 {
				t.Errorf("allowed by the operator, still excluded: %v", kinds)
			}
		} else if !reflect.DeepEqual(kinds, dicomKinds) {
			t.Errorf("excluded %v, want %v", kinds, dicomKinds)
		}
		var filter map[string]*proto.MetaCondition
		if len(kinds) > 0 {
			filter = map[string]*proto.MetaCondition{metaKind: {NoneOf: kinds}}
		}
		slices.Sort(want)
		for name, run := range search {
			got, err := run(filter)
			slices.Sort(got)
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%s, allowed %t: %v %v, want %v", name, allowed, got, err, want)
			}
		}
	}
}

// GET /v1/features says the same as ListFeatures.
func TestFeaturesNameTheExcludedKinds(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	for _, allowed := range []bool{true, false} {
		s.Dicom.Embed = allowed
		var got featureList
		rec := owuiCall(s, nil, http.MethodGet, "/v1/features", nil, nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !slices.Equal(got.ProviderExcludedKinds, s.providerExcludedKinds()) ||
			strings.Contains(rec.Body.String(), "providerExcludedKinds") == allowed {
			t.Errorf("allowed %t: %s %v", allowed, rec.Body.String(), err)
		}
	}
}

// An option the vector search cannot honour is refused with 422.
func TestVectorSearchRefusesOptionsItCannotHonour(t *testing.T) {
	s, _ := embedServer(t, true)
	for _, option := range []string{
		`"readLevel":"later"`, `"graphExpand":{"graphKinds":["cousins"]}`, `"latencyTargetMs":-1`, `"passageLines":-1`,
	} {
		rec := httptest.NewRecorder()
		body := `{"collection":"docs","query":"red wombat",` + option + `}`
		s.handleVectorSearch(rec, httptest.NewRequest(http.MethodPost, "/v1/vector-search", strings.NewReader(body)))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d: %s", option, rec.Code, rec.Body)
		}
	}
}

package main

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand"
	"net/http"
	"reflect"
	"testing"
	"time"

	"mddb/internal/embedding"
)

// SRCH-023 after a reindex: a collection that keeps its vectors quantized in
// the store has indexes made of the same vectors the store returns, so its
// checkpoint is accepted at the next start.

// textEmbedding gives each text its own vector, the same one every time.
type textEmbedding struct{ mockEmbedding }

func (e *textEmbedding) Embed(_ context.Context, text string, _ embedding.Role) ([]float32, error) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	rng := rand.New(rand.NewSource(int64(h.Sum32()))) // #nosec G404 -- test data
	v := make([]float32, e.dims)
	for i := range v {
		v[i] = rng.Float32()*2 - 1
	}
	return v, nil
}

// waitForReindexTraining waits until every index a checkpoint keeps for the
// collection has built its structure: a reindex trains them behind its answer.
func waitForReindexTraining(t *testing.T, s *Server, collection string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for name, p := range s.checkpointedIndexes(collection) {
		for p.PersistStamp(collection) == 0 {
			if time.Now().After(deadline) {
				t.Fatalf("%s was not trained after the reindex", name)
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func TestVectorPersistReadsTheCheckpointAfterAReindex(t *testing.T) {
	const docs = 60
	cases := map[string]struct {
		quantization string
		diskOnly     bool
		indexes      int
	}{
		"float32":        {"", false, 6},
		"int8":           {"int8", false, 7},
		"int4":           {"int4", false, 7},
		"int8 disk-only": {"int8", true, 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := persistServer(t, nil)
			configureQuantized(t, s, c.quantization, c.diskOnly)
			for i := range docs {
				addTestDoc(t, s, "docs", fmt.Sprint("k", i), "en", fmt.Sprint("document number ", i), nil)
			}
			s.Embedding = &textEmbedding{mockEmbedding{dims: len(persistQuery), model: "m"}}
			loadAndTrain(t, s)
			if rec := doRequest(t, s.handleVectorReindex, map[string]any{"collection": "docs", "force": true}); rec.Code != http.StatusOK {
				t.Fatalf("reindex: %d %s", rec.Code, rec.Body.String())
			}
			waitForReindexTraining(t, s, "docs")
			before := searchAll(s, "docs")
			restart(t, s, true)

			loadAndTrain(t, s)
			st := s.vectorLoad.persist.status("docs")
			if st == nil || st.Source != annFromDisk || st.CaughtUp != 0 || len(st.Indexes) != c.indexes || !st.current {
				t.Fatalf("the load after the reindex: %+v", st)
			}
			if after := searchAll(s, "docs"); !reflect.DeepEqual(before, after) {
				t.Fatalf("answers changed:\n%v\n%v", before, after)
			}
		})
	}
}

// Summaries are stored as they were embedded whatever the collection's
// quantization, so their index holds what a restart loads.
func TestReindexStoresSummariesUnrounded(t *testing.T) {
	s := persistServer(t, nil)
	configureQuantized(t, s, "int8", false)
	s.Embedding = &textEmbedding{mockEmbedding{dims: len(persistQuery), model: "m"}}
	var res vectorReindexResult
	s.reindexSummary(context.Background(), "docs", "a", "a summary", true, &res)
	want, _ := s.Embedding.Embed(context.Background(), "a summary", embedding.RoleDocument)
	if rec := s.VectorStore.GetSummary("docs", "a"); len(res.Errors) != 0 || rec == nil || !reflect.DeepEqual(rec.Vector, want) {
		t.Fatalf("stored %+v, errors %v, want %v", rec, res.Errors, want)
	}
}

// Vectors that cannot be read back train nothing.
func TestReindexTrainsNothingFromAnUnreadableStore(t *testing.T) {
	s := persistServer(t, nil)
	other, cleanup := newHandlerTestServer(t)
	cleanup() // closes its database
	s.VectorStore = other.VectorStore
	s.trainAfterReindex("docs", vectorReindexResult{Embedded: 1}, false)
	if stamp := s.indexStamp("docs"); stamp.sum != 0 {
		t.Fatalf("something was trained: %+v", stamp)
	}
}

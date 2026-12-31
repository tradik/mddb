package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"mddb/internal/binlog"
	"mddb/internal/fts"
	"mddb/internal/metrics"
	"mddb/internal/storage"
	vec "mddb/internal/vector"

	bolt "go.etcd.io/bbolt"
)

// A document key can identify a person, so no message about a document that
// could not be indexed repeats one: it gives the collection and docRef, the
// storage.KeyRef of the document's ID.

// refusingIndexer takes no vector.
type refusingIndexer struct{ serverIndexes }

func (refusingIndexer) DocumentExists(string, string) bool           { return true }
func (refusingIndexer) IndexChunk(string, string, []float32) error   { return errors.New("refused") }
func (refusingIndexer) IndexSummary(string, string, []float32) error { return errors.New("refused") }
func (refusingIndexer) IndexImage(string, string, []float32) error   { return errors.New("refused") }

func TestIndexingFailuresLogNoKeys(t *testing.T) {
	delay := embeddingRetryDelay
	embeddingRetryDelay = 0
	defer func() { embeddingRetryDelay = delay }()

	const key = "dicom/2.25.777/2.25.888"
	s, provider, cleanup := multimodalServer(t)
	defer cleanup()
	doc := addTestDoc(t, s, "mm", key, "en", "wombat burrow", nil)
	job := EmbeddingJob{Collection: "mm", DocID: doc.ID, ContentMD: "another text", Summary: "its summary", Image: true}
	down := summaryFixedEmbedding{err: errors.New("provider down")}
	worker := func(p summaryFixedEmbedding, ix chunkIndexer) *EmbeddingWorker {
		w := NewEmbeddingWorker(p, s.VectorStore, s.VectorIndex, 1)
		w.metrics = metrics.NewMetrics(false, nil)
		w.SetIndexer(ix)
		return w
	}
	emptyDB, err := bolt.Open(filepath.Join(t.TempDir(), "empty.db"), 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = emptyDB.Close() }()
	noBucket := worker(summaryFixedEmbedding{v: []float32{1, 0, 0}}, refusingIndexer{serverIndexes{s}})
	noBucket.vectorStore = vec.NewVectorStore(emptyDB)
	image := &EmbeddingWorker{provider: provider, vectorStore: s.VectorStore, indexer: refusingIndexer{serverIndexes{s}}, metrics: metrics.NewMetrics(false, nil)}
	if err := s.putImageBytes("mm", doc.ID, solidPNG(20, 20, fixtureRed)); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		message string
		run     func()
	}{
		{"embedding attempt failed", func() { worker(down, serverIndexes{s}).processChunks(job) }},
		{"embedding failed after all attempts", func() { worker(down, serverIndexes{s}).processChunks(job) }},
		{"embedded chunk refused by the vector index", func() {
			worker(summaryFixedEmbedding{v: []float32{1, 0, 0}}, refusingIndexer{serverIndexes{s}}).processChunks(job)
		}},
		{"failed to store embedding", func() { noBucket.processChunks(job) }},
		{"embedding job dropped", func() { worker(down, serverIndexes{s}).dropJob(job) }},
		{"summary embedding failed", func() { worker(down, serverIndexes{s}).processSummary(job) }},
		{"summary embedding failed", func() {
			worker(summaryFixedEmbedding{v: []float32{1, 0, 0}}, refusingIndexer{serverIndexes{s}}).processSummary(job)
		}},
		{"image embedding failed", func() { image.processImage(job) }},
		{"Replication applier refused a vector", func() {
			NewReplicationApplier(s).applyVector(&binlog.BinlogEntry{Type: binlog.BinlogPut,
				Key: []byte("vec|mm|" + doc.ID + "#0"), Value: vec.MarshalEmbeddingRecord(&vec.EmbeddingRecord{})})
		}},
		{"FTS indexing failed", func() {
			s.FTSIndex.SetRouter(writeRefusingRouter{s.router()})
			s.indexBatchFTS("mm", []fts.BulkDoc{{DocID: doc.ID, Content: "text", Lang: "en"}})
		}},
		{"FTS reindex failed", func() {
			if res, err := s.reindexCollectionFTS("mm"); err != nil || res.Failed == 0 {
				t.Errorf("reindex: %+v %v", res, err)
			}
		}},
	} {
		logged := captureLog(t)
		c.run()
		got := logged.String()
		if strings.Contains(got, "2.25.") {
			t.Errorf("%s: the key is in the log: %s", c.message, got)
		}
		for _, want := range []string{c.message, "collection=mm", "docRef=" + storage.KeyRef(doc.ID)} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q is not in the log: %s", c.message, want, got)
			}
		}
	}
}

// Whoever starts a reindex may write the collection, and learns from the
// answer which documents failed.
func TestVectorReindexAnswerNamesDocuments(t *testing.T) {
	s, _, cleanup := multimodalServer(t)
	defer cleanup()
	s.Embedding = summaryFixedEmbedding{err: errors.New("provider down")}
	doc := addTestDoc(t, s, "mm", "a", "en", "text", nil)
	var res vectorReindexResult
	s.reindexSummary(t.Context(), "mm", doc.ID, "its summary", true, &res)
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "summary of "+doc.ID+": ") {
		t.Errorf("%q", res.Errors)
	}
}

// A follower indexes a replicated chunk under the document's whole ID, which
// holds the separator of the entry's key.
func TestReplicatedVectorKeepsItsDocument(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	id := genID("c", "a", "en")
	entry := &binlog.BinlogEntry{Type: binlog.BinlogPut, Key: []byte("vec|c|" + id + "#0"),
		Value: vec.MarshalEmbeddingRecord(&vec.EmbeddingRecord{Vector: []float32{1, 0, 0}, Dimensions: 3})}
	NewReplicationApplier(s).applyVector(entry)
	s.VectorIndex.SetReady()
	if hits := s.VectorIndex.Search("c", []float32{1, 0, 0}, 5, 0, vec.CosineSimilarity); len(hits) != 1 || hits[0].DocID != id+"#0" {
		t.Errorf("hits %+v, want %s", hits, id)
	}
	entry.Type = binlog.BinlogDelete
	NewReplicationApplier(s).applyVector(entry)
	if n := s.VectorIndex.CollectionSize("c"); n != 0 {
		t.Errorf("%d vectors after the delete", n)
	}
}

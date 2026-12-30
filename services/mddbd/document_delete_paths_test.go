package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"

	"mddb/internal/binlog"
	"mddb/internal/geo"
	"mddb/internal/storage"
	vec "mddb/internal/vector"
	proto "mddb/proto"
)

// deletePathsServer stores the given documents of "c" with everything a
// document can own: revisions, metadata, a TTL, full text, a geo point, chunk
// and legacy vectors, a summary vector, image bytes and an image vector.
func deletePathsServer(t *testing.T, keys ...string) *Server {
	t.Helper()
	s, cleanup := newHandlerTestServer(t)
	t.Cleanup(cleanup)
	s.GeoIndex, s.GeoHashIndex, s.GeoStore = geo.NewGeoIndex(), geo.NewGeoHashIndex(), geo.NewGeoStore(s.DB)
	if err := s.GeoStore.EnsureBucket(); err != nil {
		t.Fatal(err)
	}
	s.GeoStore.SetRouter(s.router())
	s.TTLManager.SetRouter(s.router())
	s.FTSIndex.SetRouter(s.router())
	s.VectorStore.SetRouter(s.router())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	v := []float32{1, 0, 0}
	for _, k := range keys {
		for rev := range 5 {
			_, _, err := s.addDocument("c", k, "en", map[string][]string{"group": {strings.TrimRight(k, "ab") + "-"}, "rev": {fmt.Sprint(rev)},
				"geo_lat": {"52.5"}, "geo_lng": {"13.4"}}, fmt.Sprintf("red fox %d", rev), 3600, true)
			must(err)
		}
		id := genID("c", k, "en")
		must(s.GeoStore.Put("c", id, 52.5, 13.4))
		if k == "b" { // stored before vectors were chunked
			must(s.VectorStore.Put("c", id, v, "m", "h"))
		} else {
			must(s.VectorStore.PutChunks("c", id, []vec.ChunkEmbedding{{ChunkIndex: 0, Vector: v}, {ChunkIndex: 1, Vector: v}, {ChunkIndex: 2, Vector: v}}, "m", "h"))
		}
		must(s.VectorStore.PutSummary("c", id, v, "m", "h"))
		must(s.summaries().add("c", id, v, false))
		must(s.putImageBytes("c", id, []byte("png")))
		must(s.VectorStore.PutImage("c", id, v, "m", "h"))
		must(s.imageIndex().add("c", id, v, false))
	}
	return s
}

// keysNaming returns every stored key that contains id, as bucket/key, in
// every file of the server. The access history (temporal) is a log of what
// happened, kept after a delete.
func keysNaming(t *testing.T, s *Server, id string) []string {
	t.Helper()
	var out []string
	if err := s.DBViewAll(func(tx *bolt.Tx) error {
		return tx.ForEach(func(name []byte, b *bolt.Bucket) error {
			return b.ForEach(func(k, _ []byte) error {
				if bytes.Contains(k, []byte(id)) {
					out = append(out, string(name)+"/"+string(k))
				}
				return nil
			})
		})
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// Every way to delete a document removes all of it, and nothing of its
// neighbours.
func TestEveryDeletePathLeavesNothing(t *testing.T) {
	ctx := context.Background()
	gone := []string{"a", "b"}
	docs := []map[string]string{{"key": "a", "lang": "en"}, {"key": "b", "lang": "en"}}
	post := func(h func(*Server) http.HandlerFunc, body any) func(*testing.T, *Server) error {
		return func(t *testing.T, s *Server) error {
			if rec := doRequest(t, h(s), body); rec.Code != http.StatusOK {
				return fmt.Errorf("status %d: %s", rec.Code, rec.Body)
			}
			return nil
		}
	}
	paths := map[string]func(*testing.T, *Server) error{
		"REST delete": func(t *testing.T, s *Server) error {
			for _, d := range docs {
				if err := post(func(s *Server) http.HandlerFunc { return s.handleDelete },
					map[string]string{"collection": "c", "key": d["key"], "lang": "en"})(t, s); err != nil {
					return err
				}
			}
			return nil
		},
		"REST delete-batch": post(func(s *Server) http.HandlerFunc { return s.handleDeleteBatch },
			map[string]any{"collection": "c", "documents": docs}),
		"delete where": func(_ *testing.T, s *Server) error {
			_, err := s.RunWhere(WhereDelete, WhereRequest{Collection: "c", FilterMeta: map[string][]string{"group": {"-"}}})
			return err
		},
		"gRPC DeleteBatch": func(_ *testing.T, s *Server) error {
			g := &GRPCServer{server: s, batchDeleter: NewBatchDeleter(s, 2)}
			_, err := g.DeleteBatch(ctx, &proto.DeleteBatchRequest{Collection: "c",
				Documents: []*proto.DeleteDocument{{Key: "a", Lang: "en"}, {Key: "b", Lang: "en"}}})
			return err
		},
		"MCP batch": func(_ *testing.T, s *Server) error {
			_, err := (&DirectClient{server: s}).DeleteBatch(ctx, &MCPDeleteBatchRequest{Collection: "c",
				Documents: []MCPDeleteDocument{{Key: "a", Lang: "en"}, {Key: "b", Lang: "en"}}})
			return err
		},
		"expiry": func(_ *testing.T, s *Server) error {
			for _, k := range gone {
				if err := (serverTTLReaper{s: s}).DeleteDocument("c", s.whereDoc("c", genID("c", k, "en"))); err != nil {
					return err
				}
			}
			return nil
		},
	}
	for name, del := range paths {
		t.Run(name, func(t *testing.T) {
			s := deletePathsServer(t, "a", "b", "kept")
			before := keysNaming(t, s, genID("c", "kept", "en"))
			if err := del(t, s); err != nil {
				t.Fatal(err)
			}
			for _, k := range gone {
				id := genID("c", k, "en")
				if left := keysNaming(t, s, id); len(left) != 0 {
					t.Errorf("%s left behind: %v", k, left)
				}
				if s.summaries().has("c", id) || s.imageIndex().has("c", id) {
					t.Errorf("%s is still in an in-memory index", k)
				}
			}
			if after := keysNaming(t, s, genID("c", "kept", "en")); !slices.Equal(before, after) {
				t.Errorf("the document next to them changed\nbefore %v\nafter  %v", before, after)
			}
		})
	}
}

// The delete events of a batch are the ones single deletes send.
func TestBatchDeleteSendsAnEventPerDocument(t *testing.T) {
	s := deletePathsServer(t, "a", "b")
	s.SSEHub = NewSSEHub(true, 1, 1)
	client := &sseClient{ch: make(chan []byte, 8)}
	if !s.SSEHub.addClient(client) {
		t.Fatal("sse client refused")
	}
	docs := []*proto.DeleteDocument{{Key: "a", Lang: "en"}, {Key: "b", Lang: "en"}, {Key: "a", Lang: "en"}, {Key: "none", Lang: "en"}}
	resp, err := NewBatchDeleter(s, 2).ProcessBatchDelete(context.Background(), "c", docs)
	if err != nil {
		t.Fatal(err)
	}
	// "a" is named twice: it can be deleted once.
	if resp.Deleted != 2 || resp.NotFound != 2 || resp.Failed != 0 {
		t.Fatalf("batch: %+v", resp)
	}
	if len(client.ch) != 2 {
		t.Fatalf("%d events for 2 deleted documents", len(client.ch))
	}
	for _, want := range []string{`"key":"a"`, `"key":"b"`} {
		if e := string(<-client.ch); !strings.Contains(e, "event: doc.deleted") || !strings.Contains(e, want) {
			t.Errorf("event %q, want the delete of %s", e, want)
		}
	}
}

// What cannot be deleted is reported, not passed over: the document record in
// a read-only transaction, and a key-index entry that is not a value.
func TestDeleteDocReportsARecordItCannotDelete(t *testing.T) {
	s := deletePathsServer(t, "a")
	ref := docRef{"c", "a", "en", genID("c", "a", "en")}
	if err := s.DBViewC("c", func(tx *bolt.Tx) error {
		var bo binlog.BinlogOps
		_, err := s.deleteDocTx(tx, &bo, ref, "")
		return err
	}); err == nil {
		t.Fatal("a read-only transaction deleted a document")
	}
	nestBucket(t, s, "c", "bykey", storage.ByKeyKey("c", "a", "en"))
	if err := s.deleteDocumentInternal("c", "a", "en"); err == nil {
		t.Fatal("an index entry that cannot be deleted was passed over")
	}
	if s.whereDoc("c", ref.docID) == nil {
		t.Error("a delete that failed removed the document")
	}
}

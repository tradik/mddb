package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mddb/internal/storage"
	"mddb/internal/ttl"
	proto "mddb/proto"

	bolt "go.etcd.io/bbolt"
)

// A document's own ExpiresAt and the TTL index agree after every write, so
// the cleanup deletes what expired and nothing else. The tests write with a
// TTL of an hour and run the cleanup as if two hours had passed.

const (
	testTTL   = int64(3600)
	afterTTL  = 2 * testTTL
	longerTTL = 10 * testTTL
)

// ttlRewriteServer is a test server whose TTL manager finds the collections
// in either storage layout, holding c/k written with testTTL.
func ttlRewriteServer(t *testing.T) *Server {
	t.Helper()
	s, cleanup := newHandlerTestServer(t)
	t.Cleanup(cleanup)
	s.TTLManager.SetRouter(s.router())
	if _, _, err := s.addDocument("c", "k", "en", map[string][]string{"kind": {"a"}}, "first", testTTL, true); err != nil {
		t.Fatal(err)
	}
	if ttlIndexed(s, "k") == 0 {
		t.Fatal("a document written with a TTL is not in the index")
	}
	return s
}

// ttlIndexed counts the entries of the TTL index, both keys, that name a
// document of collection c.
func ttlIndexed(s *Server, key string) int {
	n := 0
	id := genID("c", key, "en")
	_ = s.DBViewC("c", func(tx *bolt.Tx) error {
		for _, name := range []string{"ttl", "ttlrev"} {
			_ = tx.Bucket([]byte(name)).ForEach(func(k, _ []byte) error {
				if strings.HasSuffix(string(k), "c|"+id) {
					n++
				}
				return nil
			})
		}
		return nil
	})
	return n
}

// cleanupIn runs the cleanup as it would run in seconds from now and
// reports whether c/key is still stored.
func cleanupIn(s *Server, seconds int64, key string) bool {
	s.TTLManager.Cleanup(time.Now().Unix() + seconds)
	return s.loadDocByID("c", genID("c", key, "en"), true) != nil
}

func ttlBatchOf(key string) []*proto.BatchDocument {
	return []*proto.BatchDocument{{Key: key, Lang: "en", ContentMd: "second"}}
}

func TestAWriteWithoutATTLKeepsTheDocument(t *testing.T) {
	ctx := context.Background()
	zero := int64(0)
	for name, write := range map[string]func(*Server) error{
		"REST add": func(s *Server) error {
			rec := httptest.NewRecorder()
			s.handleAdd(rec, httptest.NewRequest(http.MethodPost, "/v1/add",
				strings.NewReader(`{"collection":"c","key":"k","lang":"en","contentMd":"second"}`)))
			return statusError(rec)
		},
		"gRPC add": func(s *Server) error {
			_, err := (&GRPCServer{server: s}).Add(ctx, &proto.AddRequest{Collection: "c", Key: "k", Lang: "en", ContentMd: "second"})
			return err
		},
		"MCP add": func(s *Server) error {
			_, err := NewDirectClient(s).Add(ctx, &MCPAddRequest{Collection: "c", Key: "k", Lang: "en", ContentMD: "second"})
			return err
		},
		"REST batch": func(s *Server) error {
			_, _, err := s.processBatchWithDocs(ctx, "c", ttlBatchOf("k"))
			return err
		},
		"gRPC batch": func(s *Server) error {
			_, err := NewBatchProcessor(s, 1).ProcessBatch(ctx, "c", ttlBatchOf("k"))
			return err
		},
		"extreme batch": func(s *Server) error {
			_, err := NewFinalBatchProcessor(s, 1).ProcessBatch(ctx, "c", ttlBatchOf("k"))
			return err
		},
		"ingest": func(s *Server) error {
			_, err := s.ingestDocuments(ctx, "c", []IngestDocumentHTTP{{Key: "k", Lang: "en", ContentMD: "second"}}, IngestOptionsHTTP{})
			return err
		},
		"update with ttl 0": func(s *Server) error {
			_, err := s.updateDocument("c", "k", "en", DocPatch{TTL: &zero})
			return err
		},
		"set_ttl 0": func(s *Server) error {
			_, err := s.setDocumentTTL("c", "k", "en", 0)
			return err
		},
		"set_ttl_where 0": func(s *Server) error {
			_, err := s.RunWhere(WhereSetTTL, WhereRequest{Collection: "c", FilterMeta: map[string][]string{"kind": {"a"}}, TTL: &zero})
			return err
		},
		"restore of a revision": func(s *Server) error {
			_, err := s.restoreRevision(t.Context(), "c", "k", "en", firstRevision(s))
			return err
		},
		"delete and add": func(s *Server) error {
			if err := s.deleteDocumentInternal("c", "k", "en"); err != nil {
				return err
			}
			_, _, err := s.addDocument("c", "k", "en", nil, "second", 0, true)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := ttlRewriteServer(t)
			if err := write(s); err != nil {
				t.Fatal(err)
			}
			if n := ttlIndexed(s, "k"); n != 0 {
				t.Errorf("%d index entries left for a document without a TTL", n)
			}
			if !cleanupIn(s, afterTTL, "k") {
				t.Error("the cleanup deleted a live document")
			}
		})
	}
}

// statusError is an error for an answer other than 200.
func statusError(rec *httptest.ResponseRecorder) error {
	if rec.Code != http.StatusOK {
		return invalidInput(rec.Body.String())
	}
	return nil
}

// firstRevision is the timestamp of the oldest revision of c/k.
func firstRevision(s *Server) (at int64) {
	prefix := storage.RevPrefix("c", genID("c", "k", "en"))
	_ = s.DBViewC("c", func(tx *bolt.Tx) error {
		k, _ := tx.Bucket([]byte("rev")).Cursor().Seek(prefix)
		for _, d := range string(k[len(prefix):]) {
			at = at*10 + int64(d-'0')
		}
		return nil
	})
	return at
}

func TestALaterTTLReplacesTheEarlier(t *testing.T) {
	longer := longerTTL
	for name, write := range map[string]func(*Server) error{
		"add": func(s *Server) error {
			_, _, err := s.addDocument("c", "k", "en", nil, "second", longerTTL, true)
			return err
		},
		"ingest": func(s *Server) error {
			_, err := s.ingestDocuments(context.Background(), "c", []IngestDocumentHTTP{{Key: "k", Lang: "en", ContentMD: "second", TTL: longerTTL}}, IngestOptionsHTTP{})
			return err
		},
		"update": func(s *Server) error {
			_, err := s.updateDocument("c", "k", "en", DocPatch{TTL: &longer})
			return err
		},
		"set_ttl": func(s *Server) error {
			_, err := s.setDocumentTTL("c", "k", "en", longerTTL)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := ttlRewriteServer(t)
			if err := write(s); err != nil {
				t.Fatal(err)
			}
			if n := ttlIndexed(s, "k"); n != 2 {
				t.Errorf("%d index entries, want the forward and the reverse key", n)
			}
			if !cleanupIn(s, afterTTL, "k") {
				t.Fatal("deleted at the old deadline")
			}
			if cleanupIn(s, 2*longerTTL, "k") {
				t.Error("still stored after the new deadline")
			}
		})
	}
}

// A partial update that does not mention the TTL leaves it as it was.
func TestAPartialUpdateKeepsTheTTL(t *testing.T) {
	content := "second"
	for name, write := range map[string]func(*Server) error{
		"update": func(s *Server) error {
			_, err := s.updateDocument("c", "k", "en", DocPatch{Content: &content})
			return err
		},
		"batch update": func(s *Server) error {
			_, err := NewBatchUpdater(s, 1).ProcessBatchUpdate(context.Background(), "c", []*proto.UpdateDocument{{Key: "k", Lang: "en", ContentMd: content}})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := ttlRewriteServer(t)
			if err := write(s); err != nil {
				t.Fatal(err)
			}
			if doc := s.loadDocByID("c", genID("c", "k", "en"), true); doc.ContentMD != content || doc.ExpiresAt == 0 {
				t.Errorf("after the update: %+v", doc)
			}
			if cleanupIn(s, afterTTL, "k") {
				t.Error("still stored after its deadline")
			}
		})
	}
}

func TestADeletedDocumentLeavesNoTTLEntry(t *testing.T) {
	for name, del := range map[string]func(*Server) error{
		"delete": func(s *Server) error { return s.deleteDocumentInternal("c", "k", "en") },
		"batch delete": func(s *Server) error {
			_, err := NewBatchDeleter(s, 1).ProcessBatchDelete(context.Background(), "c", []*proto.DeleteDocument{{Key: "k", Lang: "en"}})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := ttlRewriteServer(t)
			if err := del(s); err != nil {
				t.Fatal(err)
			}
			if n := ttlIndexed(s, "k"); n != 0 {
				t.Errorf("%d index entries of a deleted document", n)
			}
		})
	}
}

// An ingested document expires by itself, like one added with a TTL, and
// disappears from reads at its time instead of at the next cleanup.
func TestIngestStoresTheExpiryInTheDocument(t *testing.T) {
	for name, extreme := range map[string]bool{"standard": false, "extreme": true} {
		t.Run(name, func(t *testing.T) {
			s := ttlRewriteServer(t)
			if extreme {
				s.UseExtreme, s.finalBatchProcessor = true, NewFinalBatchProcessor(s, 1)
			}
			before := time.Now().Unix()
			resp, err := s.ingestDocuments(context.Background(), "c", []IngestDocumentHTTP{
				{Key: "short", Lang: "en", ContentMD: "x", TTL: testTTL},
				{Key: "twice", Lang: "en", ContentMD: "x", TTL: testTTL},
				{Key: "twice", Lang: "en", ContentMD: "y"},
			}, IngestOptionsHTTP{})
			if err != nil || resp.Failed != 0 {
				t.Fatalf("%+v %v", resp, err)
			}
			doc := s.loadDocByID("c", genID("c", "short", "en"), true)
			if doc == nil || doc.ExpiresAt < before+testTTL {
				t.Fatalf("stored without its expiry: %+v", doc)
			}
			if ttlIndexed(s, "short") != 2 || ttlIndexed(s, "twice") != 0 {
				t.Errorf("index entries: %d for the TTL, %d for the later document without one", ttlIndexed(s, "short"), ttlIndexed(s, "twice"))
			}
			if cleanupIn(s, afterTTL, "short") {
				t.Error("still stored after its deadline")
			}
			if !cleanupIn(s, afterTTL, "twice") {
				t.Error("the later document has no TTL and was deleted")
			}
		})
	}
}

// Databases written before 2.19.16 hold index entries whose document has no
// ExpiresAt. Ingest left them for documents that must expire, a write
// without a TTL for documents that must stay.
func TestEntriesOfOlderReleases(t *testing.T) {
	s := ttlRewriteServer(t)
	rewritten := s.loadDocByID("c", genID("c", "k", "en"), true)
	addTestDoc(t, s, "c", "k", "en", "second", nil)
	ingested := addTestDoc(t, s, "c", "ingested", "en", "x", nil)
	for _, d := range []storage.Doc{*rewritten, ingested} {
		if err := s.TTLManager.Set("c", d.ID, rewritten.ExpiresAt); err != nil {
			t.Fatal(err)
		}
	}
	// A patch that does not mention the TTL does not make it permanent.
	if _, err := s.updateDocument("c", "ingested", "en", DocPatch{HasMeta: true, Meta: map[string][]string{"a": {"b"}}}); err != nil {
		t.Fatal(err)
	}

	if cleanupIn(s, afterTTL, "ingested") {
		t.Error("a document ingested with a TTL never expires")
	}
	if !cleanupIn(s, afterTTL, "k") {
		t.Error("a document written again without a TTL was deleted")
	}
	if n := ttlIndexed(s, "k"); n != 0 {
		t.Errorf("%d stale entries kept", n)
	}
}

// The reaper deletes the version it found expired: one renewed after the
// scan stays.
func TestTheReaperKeepsADocumentRenewedMeanwhile(t *testing.T) {
	s := ttlRewriteServer(t)
	found := s.loadDocByID("c", genID("c", "k", "en"), true)
	if _, err := s.setDocumentTTL("c", "k", "en", longerTTL); err != nil {
		t.Fatal(err)
	}
	if err := (serverTTLReaper{s: s}).DeleteDocument("c", found); err == nil {
		t.Error("deleted a version other than the one found expired")
	}
	if s.loadDocByID("c", genID("c", "k", "en"), true) == nil {
		t.Error("the renewed document is gone")
	}
}

// A write whose TTL entry cannot be stored fails whole, so no document is
// left that would never expire. A nested bucket in place of the entry's old
// key refuses the change.
func TestAWriteThatCannotStoreItsTTLFails(t *testing.T) {
	longer := longerTTL
	for name, write := range map[string]func(*Server) error{
		"add": func(s *Server) error {
			_, _, err := s.addDocument("c", "k", "en", nil, "second", longerTTL, true)
			return err
		},
		"update": func(s *Server) error {
			_, err := s.updateDocument("c", "k", "en", DocPatch{TTL: &longer})
			return err
		},
		"set_ttl": func(s *Server) error {
			_, err := s.setDocumentTTL("c", "k", "en", longerTTL)
			return err
		},
		"delete": func(s *Server) error { return s.deleteDocumentInternal("c", "k", "en") },
		"batch": func(s *Server) error {
			resp, _, err := s.processBatchWithDocs(context.Background(), "c", ttlBatchOf("k"))
			if err == nil && resp.Failed == 0 {
				t.Errorf("batch: %+v", resp)
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := ttlRewriteServer(t)
			blockTTLEntry(t, s)
			if err := write(s); err == nil {
				t.Error("the write succeeded")
			}
		})
	}
}

// A batch update counts such a document as failed.
func TestABatchUpdateThatCannotStoreItsTTLFails(t *testing.T) {
	s := ttlRewriteServer(t)
	bu := NewBatchUpdater(s, 1)
	updated := bu.parallelProcess(context.Background(), "c", []*proto.UpdateDocument{{Key: "k", Lang: "en", ContentMd: "second"}}, time.Now().Unix())
	updated[0].Doc.ExpiresAt += longerTTL
	blockTTLEntry(t, s)
	resp, err := bu.commitUpdate("c", updated, time.Now().Unix())
	if err != nil || resp.Failed != 1 || resp.Updated != 0 {
		t.Fatalf("%+v %v", resp, err)
	}
}

// blockTTLEntry puts a nested bucket where the forward key of c/k is.
func blockTTLEntry(t *testing.T, s *Server) {
	t.Helper()
	if err := s.DBUpdateC("c", func(tx *bolt.Tx) error {
		var keys [][]byte
		ttl.ForEachDue(tx, time.Now().Unix()+afterTTL, func(_, _ string) {
			k, _ := tx.Bucket([]byte("ttl")).Cursor().First()
			keys = append(keys, append([]byte(nil), k...))
		})
		for _, k := range keys {
			if err := tx.Bucket([]byte("ttl")).Delete(k); err != nil {
				return err
			}
			if _, err := tx.Bucket([]byte("ttl")).CreateBucket(k); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

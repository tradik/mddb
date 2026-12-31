package vector

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"mddb/internal/storage"
)

// The reasons a vector or a checkpoint is refused end up in the log. They
// name a document by the reference of its ID, never by the ID: a document key
// can identify a person.
func TestRefusalsNameNoDocument(t *testing.T) {
	const docID, chunk = "c|person@example.com|en", "c|person@example.com|en#3"
	check := func(name, got string) {
		t.Helper()
		if strings.Contains(got, "person") || !strings.Contains(got, storage.KeyRef(docID)) {
			t.Errorf("%s: %s", name, got)
		}
	}

	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)
	if err := NewHNSWIndex(8, 64, 64).Add("c", chunk, nil); err == nil {
		t.Error("an empty vector was taken")
	}
	check("the HNSW index", logged.String())

	v := []float32{1, 0}
	graph := &graphSection{dim: 2, keys: []string{chunk + "\x001", chunk + "\x002"}, live: []bool{true, true},
		hashes: []uint64{vectorFingerprint(v), vectorFingerprint(v)}, vecs: make([][]float32, 2)}
	_, _, err := graph.attach(map[string][]float32{chunk: v})
	if !errors.Is(err, ErrCheckpointCorrupt) {
		t.Fatalf("two nodes: %v", err)
	}
	check("two nodes", err.Error())
	if _, _, err = graph.attach(nil); !errors.Is(err, ErrCheckpointStale) {
		t.Fatalf("a removed vector: %v", err)
	}
	check("a removed vector", err.Error())

	// Two files that pass their checksums and hold what cannot be.
	refused := func(name string, section func(e *persistEncoder)) {
		t.Helper()
		_, err := persistDecode(persistFrame(PersistFormatVersion, persistPayload(func(e *persistEncoder) {
			persistHead(e)
			section(e)
		})))
		if !errors.Is(err, ErrCheckpointCorrupt) {
			t.Fatalf("%s: %v", name, err)
		}
		check(name, err.Error())
	}
	refused("a node without layers", func(e *persistEncoder) {
		e.u8(persistKindGraph)
		e.str("hnsw")
		for _, v := range []uint32{2, 1, 1, 0, 0} {
			e.u32(v)
		}
		e.u64(1)
		e.u64(1)
		e.str(chunk + "\x001")
		e.u8(1)
		e.u64(7)
		e.u8(0)
		e.u8(persistKindEnd)
	})
	refused("one entry twice", func(e *persistEncoder) {
		e.u8(persistKindQuantized)
		e.str("quantized")
		e.u64(2)
		for range 2 {
			e.str(chunk)
			e.u64(7)
			e.u8(1)
			e.f32s([]float32{0, 1})
			e.u32(1)
			e.u32(1)
			e.bytes([]byte{0})
		}
		e.u8(persistKindEnd)
	})
}

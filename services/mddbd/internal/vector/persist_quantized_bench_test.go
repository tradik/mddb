package vector

import (
	"path/filepath"
	"testing"
)

// What a start costs the quantized index: quantizing every stored vector
// again, or reading its section and matching it against the store. The two
// do the same corpus, so their ratio is what a checkpoint saves.

const (
	benchQuantVectors = 20000
	benchQuantDims    = 768
)

func benchQuantTypes(b *testing.B, run func(b *testing.B, qt QuantizationType, vecs map[string][]float32)) {
	vecs := persistVecs(benchQuantVectors, benchQuantDims, 41)
	for _, qt := range []QuantizationType{QuantInt8, QuantInt4} {
		b.Run(string(qt), func(b *testing.B) {
			b.ReportAllocs()
			run(b, qt, vecs)
		})
	}
}

// benchQuantFill quantizes the corpus into a fresh index.
func benchQuantFill(b *testing.B, qt QuantizationType, vecs map[string][]float32) *QuantizedVectorIndex {
	idx := NewQuantizedVectorIndex(func(string) QuantizationType { return qt })
	for id, v := range vecs {
		if err := idx.Add("c", id, v); err != nil {
			b.Fatal(err)
		}
	}
	return idx
}

func BenchmarkQuantizedRebuildByAdd(b *testing.B) {
	benchQuantTypes(b, func(b *testing.B, qt QuantizationType, vecs map[string][]float32) {
		for b.Loop() {
			benchQuantFill(b, qt, vecs)
		}
	})
}

func BenchmarkQuantizedRestoreFromSection(b *testing.B) {
	benchQuantTypes(b, func(b *testing.B, qt QuantizationType, vecs map[string][]float32) {
		path := filepath.Join(b.TempDir(), "c.ann")
		idx := benchQuantFill(b, qt, vecs)
		if _, err := WriteCheckpoint(path, CheckpointMeta{Collection: "c"}, map[string]VectorSearcher{"quantized": idx}); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			cp, err := ReadCheckpoint(path)
			if err != nil {
				b.Fatal(err)
			}
			loaded := NewQuantizedVectorIndex(func(string) QuantizationType { return qt })
			if missing, err := cp.Restore("quantized", loaded, vecs); err != nil || len(missing) != 0 {
				b.Fatalf("%v, %d missing", err, len(missing))
			}
		}
	})
}

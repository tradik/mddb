package vector

import (
	"reflect"
	"testing"
)

// StoredForm is bit for bit what the store returns, or a checkpoint of an
// index filled with it would not match the store.
func TestStoredFormIsWhatTheStoreReturns(t *testing.T) {
	vs, cleanup := reuseStore(t)
	defer cleanup()
	vectors := map[string][]float32{
		"mixed":    {0.1, -0.2, 0.3, 0.4, -0.5, 0.6, 0.7},
		"constant": {0.3, 0.3, 0.3},
		"empty":    {},
	}
	for _, qt := range []QuantizationType{"", QuantNone, QuantInt8, QuantInt4} {
		for name, v := range vectors {
			chunks := []ChunkEmbedding{{ChunkIndex: 0, Vector: v}}
			if err := vs.PutChunksQuantized("docs", name, chunks, "m", "h", qt); err != nil {
				t.Fatal(err)
			}
			rec, err := vs.Get("docs", name)
			if err != nil {
				t.Fatal(err)
			}
			if got := StoredForm(v, qt); len(got) != len(rec.Vector) || (len(got) > 0 && !reflect.DeepEqual(got, rec.Vector)) {
				t.Errorf("%s as %q: %v, the store returns %v", name, qt, got, rec.Vector)
			}
		}
	}
	if rounded := StoredForm(vectors["mixed"], QuantInt4); reflect.DeepEqual(rounded, vectors["mixed"]) {
		t.Error("int4 rounded nothing: the test compares nothing")
	}
}

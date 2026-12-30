package volume

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
)

func TestSopHash(t *testing.T) {
	sum := sha256.Sum256([]byte("7:1.2.3.4:5"))
	if got := SopHash("1.2.3.4", 5); got != hex.EncodeToString(sum[:8]) {
		t.Errorf("SopHash = %s", got)
	}
	seen := map[string]bool{}
	for _, tc := range []struct {
		uid   string
		frame int
	}{{"1.2", 1}, {"1.2", 11}, {"1.21", 1}, {"1.2", 0}, {"1.2:1", 1}, {"1.2", -1}, {"", 0}} {
		hash := SopHash(tc.uid, tc.frame)
		if seen[hash] || !isLowerHex(hash, sopHashLength) {
			t.Errorf("SopHash(%q, %d) = %s", tc.uid, tc.frame, hash)
		}
		seen[hash] = true
	}
}

func TestSliceDigest(t *testing.T) {
	values := randomBand(3, 1777) // more than one internal buffer
	raw := make([]byte, len(values)*bytesPerValue)
	putValues(raw, values)
	sum := sha256.Sum256(raw)
	if got := SliceDigest(values); got != hex.EncodeToString(sum[:]) {
		t.Errorf("SliceDigest = %s", got)
	}
}

func TestChunkKeysSortAndParse(t *testing.T) {
	hash := SopHash("1.2.3", 0)
	var keys []string
	for _, band := range []int{0, 1, 9, 10, 99, 100, 8191, maxBands - 1} {
		key, err := ChunkKey(hash, band)
		if err != nil {
			t.Fatal(err)
		}
		gotHash, gotBand, err := ParseChunkKey(key)
		if err != nil || gotHash != hash || gotBand != band {
			t.Errorf("ParseChunkKey(%q) = %s, %d, %v", key, gotHash, gotBand, err)
		}
		keys = append(keys, key)
	}
	if !slices.IsSorted(keys) {
		t.Errorf("keys do not sort: %v", keys)
	}
	if keys[1] != "p|"+hash+"|0001" || SliceKeyPrefix(hash) != "p|"+hash+"|" {
		t.Errorf("key form %q", keys[1])
	}
}

func TestInvalidChunkKeys(t *testing.T) {
	hash := SopHash("1.2.3", 0)
	for _, tc := range []struct {
		hash string
		band int
	}{{hash, -1}, {hash, maxBands}, {hash[1:], 0}, {"", 0}, {"0123456789ABCDEF", 0}, {"01234567|9abcdef", 0}} {
		if _, err := ChunkKey(tc.hash, tc.band); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("ChunkKey(%q, %d): %v", tc.hash, tc.band, err)
		}
	}
	for _, key := range []string{
		"", ManifestKey, "p|", "p|" + hash, "p|" + hash + "|", "p|" + hash + "|1", "p|" + hash + "|00001",
		"p|" + hash + "|+001", "p|" + hash + "|00x1", "p|" + hash[1:] + "|0001", "q|" + hash + "|0001",
		"p|" + hash + "|0001|",
	} {
		if _, _, err := ParseChunkKey(key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("ParseChunkKey(%q): %v", key, err)
		}
	}
}

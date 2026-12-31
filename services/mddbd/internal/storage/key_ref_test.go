package storage

import "testing"

// The reference is what `printf %s KEY | sha256sum` starts with.
func TestKeyRef(t *testing.T) {
	for key, want := range map[string]string{"abc": "ba7816bf8f01", "": "e3b0c44298fc"} {
		if got := KeyRef(key); got != want {
			t.Errorf("KeyRef(%q) = %s, want %s", key, got, want)
		}
	}
}

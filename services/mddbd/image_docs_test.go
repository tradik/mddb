package main

import "testing"

// An image document is not written when its bytes cannot be stored.
func TestWithImageBytesStorageFailure(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	closeStorage(t, s, "c")
	d := convertedDoc{Key: "a", Image: &extractedImage{Data: solidPNG(20, 20, fixtureBlue)}}
	if err := s.withImageBytes("c", "en", d, func() error { t.Error("written without its image"); return nil }); err == nil {
		t.Error("no error")
	}
}

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"math/rand/v2"
	"net/http"
	"reflect"
	"testing"
)

func TestAttachMCPImage(t *testing.T) {
	if err := attachMCPImage(context.Background(), "image/png", []byte("x")); !errors.Is(err, errMCPNoImages) {
		t.Errorf("a context without a collector: %v", err)
	}
	ctx, images := withMCPImages(context.Background())
	if err := attachMCPImage(ctx, "image/png", []byte("first")); err != nil {
		t.Fatal(err)
	}
	// Alone it would fit; with the first one it does not.
	if err := attachMCPImage(ctx, "image/png", make([]byte, mcpImagesMaxEncoded/4*3)); !errors.Is(err, errMCPImageTooLarge) {
		t.Errorf("over the message size: %v", err)
	}
	if err := attachMCPImage(ctx, "image/jpeg", []byte("second")); err != nil {
		t.Fatal(err)
	}
	got := images.addTo(mcpToolResult("autocomplete", "words"))
	want := map[string]any{"content": []map[string]any{
		{"type": "text", "text": "words"},
		{"type": "image", "mimeType": "image/png", "data": base64.StdEncoding.EncodeToString([]byte("first"))},
		{"type": "image", "mimeType": "image/jpeg", "data": base64.StdEncoding.EncodeToString([]byte("second"))},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}

// A tool that attaches nothing answers what it always did, on JSON-RPC and
// on POST /tools/call: mcpToolResult of its text, with no other item.
func TestToolsWithoutImagesKeepTheirResult(t *testing.T) {
	s, cleanup := structuredGold(t)
	defer cleanup()
	surfaces := newMCPSurfaces(s)
	for tool, args := range map[string]map[string]any{
		"get_checksum": {"collection": "gold"}, "search_documents": {"collection": "gold", "limit": 2},
		"geo_encode": {"lat": 1.0, "lng": 2.0}, "fts_languages": {},
	} {
		ts := &MCPToolServer{client: NewDirectClient(s), globalMode: ModeRW}
		text, err := ts.mcpCallTool(context.Background(), tool, args)
		if err != nil {
			t.Errorf("%s: %v", tool, err)
			continue
		}
		want := roundTrip(t, mcpToolResult(tool, text))
		if got := roundTrip(t, mcpCall(s, tool, args)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s over JSON-RPC: %v", tool, got)
		}
		rec := postToolCall(t, surfaces.http, tool, args)
		if got := decodeExact(t, rec.Body.String()); rec.Code != http.StatusOK || !reflect.DeepEqual(got, want) {
			t.Errorf("%s over POST: %d %v", tool, rec.Code, got)
		}
	}
}

// The largest image the tool serves fits in a 4 MiB message even when it does
// not compress at all.
func TestDicomImageFitsAnMCPMessage(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, dicomMCPImageMaxSize, dicomMCPImageMaxSize))
	_, _ = rand.NewChaCha8([32]byte{}).Read(img.Pix)
	s := &Server{Dicom: defaultDicomConfig()}
	ctx, images := withMCPImages(context.Background())
	res := testDicomImage("unknown")
	res.Image = img
	text, err := s.attachDicomImage(ctx, res)
	if err != nil {
		t.Fatal(err)
	}
	message, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": images.addTo(mcpToolResult("dicom_image", text))})
	if err != nil {
		t.Fatal(err)
	}
	if raw := len(images.images[0].data); raw < len(img.Pix) {
		t.Errorf("the noise compressed to %d bytes: not the worst case", raw)
	}
	if len(message) >= 4<<20 {
		t.Errorf("the message has %d bytes", len(message))
	}
	if dicomImageDefaultSize > dicomMCPImageMaxSize {
		t.Error("the default size exceeds the tool's maximum")
	}
}

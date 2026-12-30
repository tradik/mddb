package main

import (
	"context"
	"encoding/base64"
	"errors"
)

// Images in tool results. A tool answers with a string, which becomes the
// one text item of the result; a tool that also has a picture attaches it to
// the call's context, and the transport adds it behind the text. A call that
// attaches nothing has the result it always had.

// mcpImagesMaxEncoded bounds the images of one result in base64. Clients cap
// a message at 4 MiB; the rest is for the text and the JSON around it.
const mcpImagesMaxEncoded = 4<<20 - 64<<10

// mcpImage is one image content item.
type mcpImage struct {
	mimeType string
	data     []byte
}

// mcpImageCollector holds the images of one tool call, which runs on one
// goroutine.
type mcpImageCollector struct{ images []mcpImage }

type mcpImageCollectorKey struct{}

// withMCPImages gives the tool call behind ctx a place for images.
func withMCPImages(ctx context.Context) (context.Context, *mcpImageCollector) {
	c := &mcpImageCollector{}
	return context.WithValue(ctx, mcpImageCollectorKey{}, c), c
}

var (
	errMCPNoImages      = errors.New("this MCP call cannot return an image")
	errMCPImageTooLarge = errors.New("the image does not fit in an MCP message; ask for a smaller one")
)

// attachMCPImage adds an image to the result of the tool call behind ctx.
func attachMCPImage(ctx context.Context, mimeType string, data []byte) error {
	c, ok := ctx.Value(mcpImageCollectorKey{}).(*mcpImageCollector)
	if !ok {
		return errMCPNoImages
	}
	encoded := base64.StdEncoding.EncodedLen(len(data))
	for _, img := range c.images {
		encoded += base64.StdEncoding.EncodedLen(len(img.data))
	}
	if encoded > mcpImagesMaxEncoded {
		return errMCPImageTooLarge
	}
	c.images = append(c.images, mcpImage{mimeType: mimeType, data: data})
	return nil
}

// addTo puts the collected images behind the text of a successful result.
func (c *mcpImageCollector) addTo(result map[string]any) map[string]any {
	if len(c.images) == 0 {
		return result
	}
	content, _ := result["content"].([]map[string]any)
	for _, img := range c.images {
		content = append(content, map[string]any{
			"type": "image", "mimeType": img.mimeType, "data": base64.StdEncoding.EncodeToString(img.data),
		})
	}
	result["content"] = content
	return result
}

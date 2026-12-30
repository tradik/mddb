package main

import (
	"bytes"
	"cmp"
	"context"
	"image"
	"image/png"
	"net/http"
	"strconv"

	"mddb/internal/volume"
)

// GET /v1/dicom/image and the dicom_image tool: one slice, drawn with a
// window, as a PNG.

const (
	dicomImageDefaultSize = 1024
	dicomImageMinSize     = 16
	dicomImageMaxSize     = 2048
	// dicomMaxWindow bounds the window's numbers, far beyond any 16-bit value.
	dicomMaxWindow = 1e7
)

// dicomImageRequest names a slice and how to draw it. The tool's arguments
// decode into it, the REST route reads a query string.
type dicomImageRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	// Index is the slice, counted from 0 in the order of the manifest.
	Index int `json:"index"`
	// Center and Width are the window; both or neither. Without one, the
	// window stored with the series.
	Center *float64 `json:"center"`
	Width  *float64 `json:"width"`
	// MaxSize is the longest side in pixels; a smaller image is not enlarged.
	MaxSize int `json:"maxSize"`
}

// dicomImageResult is a drawn slice and what a reader has to know about it.
type dicomImageResult struct {
	Image *image.Gray
	Info  dicomImageInfo
}

// dicomImageInfo describes a drawn slice: the headers of the REST answer, the
// text of the tool's.
type dicomImageInfo struct {
	Key        string `json:"key"`
	StudyDate  string `json:"studyDate"`
	Modality   string `json:"modality"`
	Index      int    `json:"index"`
	SliceCount int    `json:"sliceCount"`
	// Rows and Columns are the size of the source image.
	Rows    int `json:"rows"`
	Columns int `json:"columns"`
	// WindowCenter and WindowWidth are the window the image was drawn with, in
	// Unit: HU, or empty for uncalibrated values.
	WindowCenter float64 `json:"windowCenter"`
	WindowWidth  float64 `json:"windowWidth"`
	Unit         string  `json:"unit"`
	// SlicePositionMm is the place along the slice normal; absent when the
	// source gives none.
	SlicePositionMm *float64 `json:"slicePositionMm,omitempty"`
	// BurnedIn is yes, no or unknown, as stored with the series.
	BurnedIn string `json:"burnedIn"`
}

func (q *dicomImageRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	if q.Index < 0 || q.Index >= volume.MaxSlices {
		return dicomInvalid("index must be 0 to %d", volume.MaxSlices-1)
	}
	if (q.Center == nil) != (q.Width == nil) {
		return dicomInvalid("center and width must be given together")
	}
	if q.Center != nil {
		if c, w := *q.Center, *q.Width; !(c >= -dicomMaxWindow && c <= dicomMaxWindow && w >= 1 && w <= dicomMaxWindow) {
			return dicomInvalid("center and width must be finite numbers, and width at least 1")
		}
	}
	q.MaxSize = cmp.Or(q.MaxSize, dicomImageDefaultSize)
	if q.MaxSize < dicomImageMinSize || q.MaxSize > dicomImageMaxSize {
		return dicomInvalid("maxSize must be %d to %d", dicomImageMinSize, dicomImageMaxSize)
	}
	return nil
}

func (s *Server) handleDicomImage(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomImageRequest, *dicomImageResult]{
		method: http.MethodGet, decode: decodeDicomImage, run: s.dicomImage, write: s.writeDicomImage,
	})
}

func decodeDicomImage(r *http.Request) (*dicomImageRequest, error) {
	q := dicomQuery{values: r.URL.Query()}
	req := &dicomImageRequest{
		Collection: q.values.Get("collection"), Key: q.values.Get("key"),
		Center: q.number("center"), Width: q.number("width"),
	}
	if n := q.integer("index"); n != nil {
		req.Index = *n
	}
	if n := q.integer("maxSize"); n != nil {
		req.MaxSize = *n
	}
	return req, q.err
}

// dicomImageHeaders are the headers of a REST image, which a page of another
// origin may read only when the answer exposes them.
const dicomImageHeaders = "X-Dicom-Index, X-Dicom-Slice-Count, X-Dicom-Rows, X-Dicom-Columns, X-Dicom-Window-Center, " +
	"X-Dicom-Window-Width, X-Dicom-Unit, X-Dicom-Slice-Position-Mm, X-Dicom-Burned-In, X-Dicom-Warning"

// writeDicomImage writes the PNG. REST serves an image whatever its burned-in
// state: the headers carry the state and the warning for the reader.
func (s *Server) writeDicomImage(w http.ResponseWriter, res *dicomImageResult) error {
	data, err := encodeDicomPNG(res.Image)
	if err != nil {
		return err
	}
	h, info := w.Header(), res.Info
	number := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	h.Set(headerContentType, "image/png")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Add("Access-Control-Expose-Headers", dicomImageHeaders)
	h.Set("X-Dicom-Index", strconv.Itoa(info.Index))
	h.Set("X-Dicom-Slice-Count", strconv.Itoa(info.SliceCount))
	h.Set("X-Dicom-Rows", strconv.Itoa(info.Rows))
	h.Set("X-Dicom-Columns", strconv.Itoa(info.Columns))
	h.Set("X-Dicom-Window-Center", number(info.WindowCenter))
	h.Set("X-Dicom-Window-Width", number(info.WindowWidth))
	h.Set("X-Dicom-Unit", info.Unit)
	if info.SlicePositionMm != nil {
		h.Set("X-Dicom-Slice-Position-Mm", number(*info.SlicePositionMm))
	}
	decision := s.Dicom.BurnedIn.decide(info.BurnedIn)
	h.Set("X-Dicom-Burned-In", decision.State)
	if decision.Warning != "" {
		h.Set("X-Dicom-Warning", decision.Warning)
	}
	_, _ = w.Write(data) // #nosec G705 -- a PNG this server encoded, sent as image/png with nosniff
	return nil
}

// encodeDicomPNG encodes a drawn slice, for REST and MCP alike.
func encodeDicomPNG(img *image.Gray) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// dicomImage draws the slice a validated request names. It reports the
// burned-in state as stored; the callers apply the policy.
func (s *Server) dicomImage(_ context.Context, _ *dicomImageRequest) (*dicomImageResult, error) {
	return nil, errDicomNotImplemented
}

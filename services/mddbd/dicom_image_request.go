package main

import (
	"cmp"
	"net/http"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// What an image request may ask for.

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
	// Plane is axial, coronal or sagittal; empty is axial.
	Plane string `json:"plane"`
	// Index is the slice, counted from 0 in the order of the manifest; for
	// another plane the row or the column it lies at, see dicom_plane.go.
	Index int `json:"index"`
	// Center and Width are the window; both or neither. Without one, the
	// window stored with the series.
	Center *float64 `json:"center"`
	Width  *float64 `json:"width"`
	// MaxSize is the longest side in pixels; a smaller image is not enlarged.
	MaxSize int `json:"maxSize"`
	// Mask is the key of a mask of the series, whose outline is drawn.
	Mask string `json:"mask"`
}

func (q *dicomImageRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	positions := volume.MaxDimension
	switch q.Plane = cmp.Or(q.Plane, dicomAxial); q.Plane {
	case dicomAxial:
		positions = volume.MaxSlices
	case dicomCoronal, dicomSagittal:
	default:
		return dicomInvalid("plane must be axial, coronal or sagittal")
	}
	if q.Index < 0 || q.Index >= positions {
		return dicomInvalid("index must be 0 to %d", positions-1)
	}
	if (q.Center == nil) != (q.Width == nil) {
		return dicomInvalid("center and width must be given together")
	}
	if q.Center != nil {
		if c, w := *q.Center, *q.Width; !(c >= -dicomMaxWindow && c <= dicomMaxWindow && w >= 1 && w <= dicomMaxWindow) {
			return dicomInvalid("center and width must be finite numbers, and width at least 1")
		}
	}
	if err := checkDicomMaskKey(q.Mask); err != nil {
		return err
	}
	q.MaxSize = cmp.Or(q.MaxSize, dicomImageDefaultSize)
	if q.MaxSize < dicomImageMinSize || q.MaxSize > dicomImageMaxSize {
		return dicomInvalid("maxSize must be %d to %d", dicomImageMinSize, dicomImageMaxSize)
	}
	return nil
}

func decodeDicomImage(r *http.Request) (*dicomImageRequest, error) {
	q := dicomQuery{values: r.URL.Query()}
	req := &dicomImageRequest{
		Collection: q.values.Get("collection"), Key: q.values.Get("key"), Mask: q.values.Get("mask"),
		Plane:  q.values.Get("plane"),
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

// window is the one asked for, else the one of the series, else center 40 and
// width 400 for HU, else one computed from the values of the slice.
func (q *dicomImageRequest) window(in *dicom.Instance) (dicom.Window, error) {
	if q.Center != nil {
		return dicom.Window{Center: *q.Center, Width: *q.Width}, nil
	}
	return in.DefaultWindow(0)
}

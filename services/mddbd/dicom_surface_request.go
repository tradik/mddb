package main

import (
	"cmp"
	"math"
	"net/http"
	"strconv"
	"strings"

	"mddb/internal/mesh"
	"mddb/internal/volume"
)

// GET /v1/dicom/surface: its parameters and their checks.

// dicomSurfaceRequest names a series, the interval (both ends included) or a
// mask, and, optionally, the part of the volume.
type dicomSurfaceRequest struct {
	Collection   string
	Key          string
	HuMin, HuMax *int
	Box          mesh.Box
	MaxTriangles int
	// Mask is the key of a mask of the series: the surface is that of its
	// voxels, and HuMin and HuMax are not used.
	Mask string
	// Reference is the key of the same organ's mask in another study; the
	// surface is moved onto it.
	Reference string
}

func (q *dicomSurfaceRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	if err := cmp.Or(checkDicomMaskKey(q.Mask), q.checkReference(), q.checkInterval()); err != nil {
		return err
	}
	q.MaxTriangles = cmp.Or(q.MaxTriangles, mesh.DefaultMaxTriangles)
	if q.MaxTriangles < mesh.MinMaxTriangles || q.MaxTriangles > dicomSurfaceMaxTriangles {
		return dicomInvalid("maxTriangles must be %d to %d", mesh.MinMaxTriangles, dicomSurfaceMaxTriangles)
	}
	return nil
}

func (q *dicomSurfaceRequest) checkReference() error {
	if q.Reference != "" && q.Mask == "" {
		return dicomInvalid("reference goes with mask")
	}
	return checkDicomText("reference", q.Reference, dicomMaxMaskKeyLength, false)
}

// checkInterval requires the interval of a surface that is not of a mask.
func (q *dicomSurfaceRequest) checkInterval() error {
	switch {
	case q.Mask != "":
		q.HuMin, q.HuMax = nil, nil
	case q.HuMin == nil || q.HuMax == nil:
		return dicomInvalid("huMin and huMax are required")
	case *q.HuMin > *q.HuMax || *q.HuMin < math.MinInt16 || *q.HuMax > math.MaxInt16:
		return dicomInvalid("huMin must not exceed huMax, and both lie in %d..%d", math.MinInt16, math.MaxInt16)
	}
	return nil
}

func decodeDicomSurface(r *http.Request) (*dicomSurfaceRequest, error) {
	q := dicomQuery{values: r.URL.Query()}
	req := &dicomSurfaceRequest{
		Collection: q.values.Get("collection"), Key: q.values.Get("key"),
		HuMin: q.integer("huMin"), HuMax: q.integer("huMax"), Box: q.box("box"),
		Mask: q.values.Get("mask"), Reference: q.values.Get("reference"),
	}
	if n := q.integer("maxTriangles"); n != nil {
		req.MaxTriangles = *n
	}
	return req, q.err
}

// box reads six integers: slices, rows and columns, each as start,end. An
// absent parameter is the whole volume.
func (q *dicomQuery) box(name string) mesh.Box {
	raw := q.values.Get(name)
	if raw == "" {
		return mesh.Box{}
	}
	parts := strings.Split(raw, ",")
	var n [6]int
	valid := len(parts) == len(n)
	for i := 0; valid && i < len(n); i++ {
		var err error
		n[i], err = strconv.Atoi(strings.TrimSpace(parts[i]))
		valid = err == nil
	}
	if !valid {
		q.fail(dicomInvalid("%s must be six integers: sliceStart,sliceEnd,rowStart,rowEnd,columnStart,columnEnd", name))
		return mesh.Box{}
	}
	box := mesh.Box{
		Slices: mesh.Range{Start: n[0], End: n[1]}, Rows: mesh.Range{Start: n[2], End: n[3]}, Cols: mesh.Range{Start: n[4], End: n[5]},
	}
	slices, rows, columns := dicomRange(box.Slices), dicomRange(box.Rows), dicomRange(box.Cols)
	for _, err := range []error{
		slices.check(name+" slices", volume.MaxSlices),
		rows.check(name+" rows", volume.MaxDimension),
		columns.check(name+" columns", volume.MaxDimension),
	} {
		if err != nil {
			q.fail(err)
		}
	}
	return box
}

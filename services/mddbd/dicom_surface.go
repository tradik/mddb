package main

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"mddb/internal/mesh"
	"mddb/internal/volume"
)

// GET /v1/dicom/surface: a triangle surface around the voxels of an interval,
// as a binary glTF 2.0 file. The mesh.Report travels in its asset.extras.

// dicomSurfaceRequest names a series, the interval (both ends included) and,
// optionally, the part of the volume.
type dicomSurfaceRequest struct {
	Collection   string
	Key          string
	HuMin, HuMax *int
	Box          mesh.Box
	MaxTriangles int
}

// dicomSurfaceResult is the surface and what the file says about it.
type dicomSurfaceResult struct {
	Mesh mesh.Mesh
	Meta mesh.Meta
}

func (q *dicomSurfaceRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	if q.HuMin == nil || q.HuMax == nil {
		return dicomInvalid("huMin and huMax are required")
	}
	if *q.HuMin > *q.HuMax || *q.HuMin < math.MinInt16 || *q.HuMax > math.MaxInt16 {
		return dicomInvalid("huMin must not exceed huMax, and both lie in %d..%d", math.MinInt16, math.MaxInt16)
	}
	q.MaxTriangles = cmp.Or(q.MaxTriangles, mesh.DefaultMaxTriangles)
	if q.MaxTriangles < mesh.MinMaxTriangles || q.MaxTriangles > mesh.MaxMaxTriangles {
		return dicomInvalid("maxTriangles must be %d to %d", mesh.MinMaxTriangles, mesh.MaxMaxTriangles)
	}
	return nil
}

func (s *Server) handleDicomSurface(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomSurfaceRequest, *dicomSurfaceResult]{
		method: http.MethodGet, decode: decodeDicomSurface, run: s.dicomSurface, write: writeDicomSurface,
	})
}

func decodeDicomSurface(r *http.Request) (*dicomSurfaceRequest, error) {
	q := dicomQuery{values: r.URL.Query()}
	req := &dicomSurfaceRequest{
		Collection: q.values.Get("collection"), Key: q.values.Get("key"),
		HuMin: q.integer("huMin"), HuMax: q.integer("huMax"), Box: q.box("box"),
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

// writeDicomSurface streams the file. The mesh is checked before the first
// byte, so a malformed one still gets an error status.
func writeDicomSurface(w http.ResponseWriter, res *dicomSurfaceResult) error {
	w.Header().Set(headerContentType, "model/gltf-binary")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if err := mesh.WriteGLB(w, res.Mesh, res.Meta); errors.Is(err, mesh.ErrMalformed) {
		return err
	}
	return nil // anything else is a client that went away
}

// dicomSurface builds the surface a validated request asks for. No voxel in
// the interval is an empty mesh, not an error.
func (s *Server) dicomSurface(_ context.Context, _ *dicomSurfaceRequest) (*dicomSurfaceResult, error) {
	return nil, errDicomNotImplemented
}

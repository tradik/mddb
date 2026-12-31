package main

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"

	"mddb/internal/mesh"
)

// GET /v1/dicom/surface: a triangle surface around the voxels of an interval,
// as a binary glTF 2.0 file. The mesh.Report travels in its asset.extras.

// dicomSurfaceMaxTriangles is the most a request may ask for: below what
// package mesh can build, because the whole surface stays in memory until the
// client has it.
const dicomSurfaceMaxTriangles = 1_000_000

// dicomSurfaceResult is the surface and what the file says about it.
type dicomSurfaceResult struct {
	Mesh mesh.Mesh
	Meta mesh.Meta
	// align is how the surface was moved; nil without a reference.
	align *dicomAlignment
}

func (s *Server) handleDicomSurface(w http.ResponseWriter, r *http.Request) {
	// As for a measurement: large series take longer than the write timeout.
	liftWriteDeadline(w, r)
	serveDicom(s, w, r, dicomEndpoint[*dicomSurfaceRequest, *dicomSurfaceResult]{
		method: http.MethodGet, decode: decodeDicomSurface, run: s.dicomSurface, write: writeDicomSurface, size: dicomSurfaceSize,
	})
}

// dicomSurfaceSize is how many bytes the values of a surface take in the file.
func dicomSurfaceSize(res *dicomSurfaceResult) int64 {
	return 4 * int64(len(res.Mesh.Positions)+len(res.Mesh.Normals)+len(res.Mesh.Indices))
}

// dicomSurfaceHeaders are the headers of a surface that a page of another
// origin may read.
const dicomSurfaceHeaders = "X-Dicom-Recognizable, X-Dicom-Warning, X-Dicom-Transform, X-Dicom-Registration"

// writeDicomSurface streams the file. The mesh is checked before the first
// byte, so a malformed one still gets an error status.
func writeDicomSurface(w http.ResponseWriter, res *dicomSurfaceResult) error {
	w.Header().Set(headerContentType, "model/gltf-binary")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Add("Access-Control-Expose-Headers", dicomSurfaceHeaders)
	setDicomPrivacyHeaders(w.Header(), res.Meta.Recognizable)
	if res.align != nil {
		setDicomAlignmentHeaders(w.Header(), res.align)
	}
	if err := mesh.WriteGLB(w, res.Mesh, res.Meta); errors.Is(err, mesh.ErrMalformed) {
		return err
	}
	return nil // anything else is a client that went away
}

// dicomSurfaceMaxValues bounds the values one build reads in all its passes: at
// least four over the largest selection.
const dicomSurfaceMaxValues = 4 * dicomMaxSelectedValues

// dicomSurface builds the surface a validated request asks for. No voxel in
// the interval is an empty mesh, not an error.
func (s *Server) dicomSurface(ctx context.Context, req *dicomSurfaceRequest) (*dicomSurfaceResult, error) {
	mask, err := s.seriesMask(ctx, req.Collection, req.Key, req.Mask)
	if err != nil {
		return nil, err
	}
	var res *dicomSurfaceResult
	err = s.readDicomSeries(ctx, req.Collection, req.Key, func(series *dicomSeries) (err error) {
		if res, err = series.surface(ctx, req, mask); err != nil || req.Reference == "" {
			return err
		}
		memory := &dicomMemory{}
		defer memory.release()
		align, err := s.alignDicomMask(ctx, series, mask, req.Collection, req.Reference, memory)
		if err != nil {
			return err
		}
		res.moveTo(align)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// moveTo moves the surface into the frame of a reference.
func (r *dicomSurfaceResult) moveTo(a *dicomAlignment) {
	r.align, r.Meta.ReferenceMaskKey = a, a.reference.Key
	r.Mesh.Move(a.toReference.Apply, a.toReference.Direction)
}

// surface answers req from the series, with the surface of mask unless that is
// nil.
func (d *dicomSeries) surface(ctx context.Context, req *dicomSurfaceRequest, mask *dicomMask) (*dicomSurfaceResult, error) {
	source, err := d.surfaceSource(req, mask)
	if err != nil {
		return nil, err
	}
	geometry, tolerance, err := d.surfaceGeometry()
	if err != nil {
		return nil, err
	}
	built, report, err := mesh.Build(ctx,
		mesh.Volume{Geometry: geometry, Slices: source.reader},
		mesh.Options{
			Min: source.low, Max: source.high, Box: source.box, MaxInPlane: source.maxInPlane, MaxTriangles: req.MaxTriangles,
			GapTolerance: tolerance,
		})
	switch {
	case errors.Is(err, mesh.ErrGeometry):
		return nil, dicomNoSurface("the positions or the size of its slices do not form a volume")
	case errors.Is(err, mesh.ErrTooManyTriangles):
		return nil, dicomErrorf(http.StatusConflict,
			"the surface has more than %d triangles at the coarsest sampling: choose a smaller box or a narrower range", req.MaxTriangles)
	case err != nil:
		return nil, err
	}
	meta := mesh.Meta{
		IntervalMin: req.HuMin, IntervalMax: req.HuMax, SeriesKey: d.key, StudyDate: d.studyDate,
		FrameOfReferenceUID: d.manifest.FrameOfReferenceUid, Recognizable: volumeRecognizable(d.manifest), Report: &report,
	}
	if mask != nil {
		meta.MaskKey, meta.MaskLabel = mask.Key, mask.Label
	}
	return &dicomSurfaceResult{Mesh: built, Meta: meta}, nil
}

// dicomSurfaceSource is what a surface is built from: the values low..high of
// the slices of reader, inside box.
type dicomSurfaceSource struct {
	reader     mesh.SliceReader
	low, high  int
	box        mesh.Box
	maxInPlane int
}

func (d *dicomSeries) surfaceSource(req *dicomSurfaceRequest, mask *dicomMask) (dicomSurfaceSource, error) {
	if mask != nil {
		return d.maskSurfaceSource(req.Box, mask)
	}
	if err := d.checkBox(req.Box); err != nil {
		return dicomSurfaceSource{}, err
	}
	low, high := *req.HuMin, *req.HuMax
	return dicomSurfaceSource{
		reader: &dicomSliceReader{series: d, budget: dicomSurfaceMaxValues, padding: dicomOutside(low, high)},
		low:    low, high: high, box: req.Box, maxInPlane: mesh.DefaultMaxInPlane,
	}, nil
}

// dicomOutside is the value next to an interval, for pixels a surface must not
// enclose; nil when the interval covers every value.
func dicomOutside(low, high int) *int16 {
	switch {
	case low > math.MinInt16:
		return new(int16(low - 1)) // #nosec G115 -- validate keeps both ends in the range of int16
	case high < math.MaxInt16:
		return new(int16(high + 1)) // #nosec G115 -- as above
	}
	return nil
}

// dicomNoSurface refuses a series that no request can get a surface of.
func dicomNoSurface(reason string) error {
	return dicomErrorf(http.StatusConflict, "no surface can be built from this series: %s", reason)
}

// checkBox checks the box against the series. The zero box is all of it.
func (d *dicomSeries) checkBox(box mesh.Box) error {
	if box == (mesh.Box{}) {
		return d.checkWork(dicomRange{End: len(d.manifest.Slices)})
	}
	return cmp.Or(d.checkBoxRange(box), d.checkWork(dicomRange(box.Slices)))
}

// checkBoxRange checks a box, other than the zero one, against the size of the
// series.
func (d *dicomSeries) checkBoxRange(box mesh.Box) error {
	m := d.manifest
	selected, rows, columns := dicomRange(box.Slices), dicomRange(box.Rows), dicomRange(box.Cols)
	return cmp.Or(selected.check("box slices", len(m.Slices)), rows.check("box rows", m.Rows), columns.check("box columns", m.Cols))
}

package main

import (
	"cmp"
	"context"
	"encoding/binary"
	"net/http"
	"strconv"
	"strings"

	json "mddb/internal/jsonx"
	"mddb/internal/register"
	"mddb/internal/segment"
)

// GET /v1/dicom/region: the surroundings of a mask as a box of small cubes, in
// the frame of a reference. The box depends on the reference alone, so those of
// several studies lie on each other cube by cube.

const (
	dicomRegionHU   = "hu"
	dicomRegionMask = "mask"

	dicomRegionMinSize, dicomRegionMaxSize       = 16, 160
	dicomRegionMinSpacing, dicomRegionMaxSpacing = 0.5, 5
	// dicomRegionMarginMm is how much around the organ is shown.
	dicomRegionMarginMm = 15
)

var errDicomRegionTooLarge = dicomErrorf(http.StatusConflict, "the slices of this series are too large for a region")

// dicomRegionRequest names a mask of a series and the reference.
type dicomRegionRequest struct {
	Collection, Key, Mask, Reference string
	// Spacing is the side of a cube in mm. A box that would be longer than Size
	// gets larger ones.
	Spacing *float64
	Size    int
	Content string
}

func (q *dicomRegionRequest) collectionName() string { return q.Collection }
func (*dicomRegionRequest) action() string           { return "region" }

func (q *dicomRegionRequest) validate() error {
	if err := cmp.Or(checkDicomSeries(q.Collection, q.Key), checkDicomText("mask", q.Mask, dicomMaxMaskKeyLength, true),
		checkDicomText("reference", q.Reference, dicomMaxMaskKeyLength, false)); err != nil {
		return err
	}
	if q.Spacing == nil {
		q.Spacing = new(1.0)
	}
	q.Size, q.Content = cmp.Or(q.Size, dicomRegionMaxSize), cmp.Or(q.Content, dicomRegionHU)
	switch {
	case !(*q.Spacing >= dicomRegionMinSpacing && *q.Spacing <= dicomRegionMaxSpacing):
		return dicomInvalid("spacing must be %g to %d", dicomRegionMinSpacing, dicomRegionMaxSpacing)
	case q.Size < dicomRegionMinSize || q.Size > dicomRegionMaxSize:
		return dicomInvalid("size must be %d to %d", dicomRegionMinSize, dicomRegionMaxSize)
	case q.Content != dicomRegionHU && q.Content != dicomRegionMask:
		return dicomInvalid("content must be %s or %s", dicomRegionHU, dicomRegionMask)
	}
	return nil
}

func decodeDicomRegion(r *http.Request) (*dicomRegionRequest, error) {
	q := dicomQuery{values: r.URL.Query()}
	req := &dicomRegionRequest{
		Collection: q.values.Get("collection"), Key: q.values.Get("key"), Mask: q.values.Get("mask"), Reference: q.values.Get("reference"),
		Spacing: q.number("spacing"), Size: derefInt(q.integer("size"), 0), Content: q.values.Get("content"),
	}
	return req, q.err
}

// dicomRegionResult is a box and its content, as it is sent.
type dicomRegionResult struct {
	cube  register.Cube
	body  []byte
	align *dicomAlignment
	// recognizable: see volumeRecognizable.
	recognizable string
}

func (s *Server) handleDicomRegion(w http.ResponseWriter, r *http.Request) {
	liftWriteDeadline(w, r)
	serveDicom(s, w, r, dicomEndpoint[*dicomRegionRequest, *dicomRegionResult]{
		method: http.MethodGet, decode: decodeDicomRegion, run: s.dicomRegion, write: writeDicomRegion,
		size: func(res *dicomRegionResult) int64 { return int64(len(res.body)) },
	})
}

// dicomRegionHeaders are the headers of a region that a page of another origin
// may read.
const dicomRegionHeaders = "X-Dicom-Dimensions, X-Dicom-Spacing-Mm, X-Dicom-Origin-Mm, X-Dicom-Transform, X-Dicom-Registration, " +
	"X-Dicom-Recognizable, X-Dicom-Warning"

// writeDicomRegion sends the cubes and says in the headers where they lie.
func writeDicomRegion(w http.ResponseWriter, res *dicomRegionResult) error {
	h, count := w.Header(), res.cube.Count
	h.Set(headerContentType, "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Dicom-Dimensions", strconv.Itoa(count[0])+","+strconv.Itoa(count[1])+","+strconv.Itoa(count[2]))
	h.Set("X-Dicom-Spacing-Mm", dicomNumber(res.cube.Spacing))
	h.Set("X-Dicom-Origin-Mm", dicomNumberList(res.cube.Origin[:]))
	setDicomAlignmentHeaders(h, res.align)
	h.Add("Access-Control-Expose-Headers", dicomRegionHeaders)
	setDicomPrivacyHeaders(h, res.recognizable)
	_, _ = w.Write(res.body) // an error is a client that went away
	return nil
}

// setDicomAlignmentHeaders says how the own scan lies on the reference.
func setDicomAlignmentHeaders(h http.Header, a *dicomAlignment) {
	matrix := a.toReference.Inverse().Matrix()
	h.Set("X-Dicom-Transform", dicomNumberList(matrix[:]))
	report, _ := json.Marshal(a.report)
	h.Set("X-Dicom-Registration", string(report))
}

func dicomNumberList(values []float64) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.FormatFloat(v, 'g', 9, 64)
	}
	return strings.Join(parts, ",")
}

// dicomRegion samples the series around the organ.
func (s *Server) dicomRegion(ctx context.Context, req *dicomRegionRequest) (*dicomRegionResult, error) {
	mask, err := s.seriesMask(ctx, req.Collection, req.Key, req.Mask)
	if err != nil {
		return nil, err
	}
	memory := &dicomMemory{}
	defer memory.release()
	var res *dicomRegionResult
	err = s.readDicomSeries(ctx, req.Collection, req.Key, func(d *dicomSeries) error {
		if err := cmp.Or(mask.fits(d.manifest), d.checkHU()); err != nil {
			return err
		}
		align, err := s.alignDicomMask(ctx, d, mask, req.Collection, req.Reference, memory)
		if err != nil {
			return err
		}
		res = &dicomRegionResult{
			align: align, recognizable: volumeRecognizable(d.manifest),
			cube: register.CubeAround(align.frame, align.reference.Mask, dicomRegionMarginMm, *req.Spacing, req.Size),
		}
		if req.Content == dicomRegionMask {
			res.body, err = res.cube.FillMask(ctx, align.own, align.toReference.Inverse(), mask.Mask)
			return err
		}
		res.body, err = d.regionValues(ctx, align, res.cube, memory)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// regionValues samples the values of the series, as 16-bit little endian
// numbers.
func (d *dicomSeries) regionValues(ctx context.Context, align *dicomAlignment, cube register.Cube, memory *dicomMemory) ([]byte, error) {
	source := cube.SourceFor(align.own, align.toReference.Inverse())
	bytes := source.Bytes() + 4*int64(cube.Voxels()) + 2*d.sliceValues()
	if err := memory.reserve(ctx, bytes, errDicomRegionTooLarge); err != nil {
		return nil, err
	}
	if err := source.Load(ctx, d.regionReader()); err != nil {
		return nil, err
	}
	values, err := cube.Fill(ctx, source)
	if err != nil {
		return nil, err
	}
	body := make([]byte, 0, 2*len(values))
	for _, v := range values {
		body = binary.LittleEndian.AppendUint16(body, uint16(v)) // #nosec G115 -- the bits of the value
	}
	return body, nil
}

// regionReader delivers the values with pixels marked as padding as air.
func (d *dicomSeries) regionReader() segment.SliceReader {
	reader, padding := d.maskReader()
	if padding == nil {
		return reader
	}
	return paddingAsAir{reader, *padding}
}

type paddingAsAir struct {
	segment.SliceReader

	padding int16
}

func (p paddingAsAir) ReadSlice(ctx context.Context, index int, dst []int16) error {
	err := p.SliceReader.ReadSlice(ctx, index, dst)
	for i, v := range dst {
		if v == p.padding {
			dst[i] = register.Outside
		}
	}
	return err
}

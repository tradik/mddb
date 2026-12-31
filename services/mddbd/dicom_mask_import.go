package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	json "mddb/internal/jsonx"
	"mddb/internal/segment"
)

// POST /v1/dicom/mask: store masks that were made outside the server. They
// arrive as one label volume: a byte per voxel, row by row and slice by slice
// in the order the series is stored in, raw or gzip. One mask per label.

// dicomMaskImport is the request, once its form was read.
type dicomMaskImport struct {
	Collection, Key string
	// labels are in order of value.
	labels []dicomMaskLabelOf
	volume io.ReadSeeker
}

// dicomMaskLabelOf is what a value in the volume stands for.
type dicomMaskLabelOf struct {
	value       uint8
	label, slug string
}

// dicomMaskImportResponse lists the stored masks and the labels without one.
type dicomMaskImportResponse struct {
	Masks    []*dicomMaskAnswer `json:"masks"`
	Problems []dicomMaskProblem `json:"problems"`
}

// dicomMaskProblem is a label no mask was stored for.
type dicomMaskProblem struct {
	Value   int    `json:"value"`
	Label   string `json:"label"`
	Message string `json:"message"`
}

func (q *dicomMaskImport) collectionName() string { return q.Collection }

func (*dicomMaskImport) action() string { return "mask" }

// validate has nothing left to do: the form is checked as it arrives.
func (*dicomMaskImport) validate() error { return nil }

// newDicomMaskImport reads and checks the fields of the form.
func newDicomMaskImport(collection string, fields map[string]string) (*dicomMaskImport, error) {
	q := &dicomMaskImport{Collection: collection, Key: fields["key"]}
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return nil, err
	}
	var labels map[string]string
	if json.Unmarshal([]byte(fields["labels"]), &labels) != nil || len(labels) == 0 {
		return nil, dicomInvalid(`labels must be a JSON object such as {"1":"left kidney"}`)
	}
	slugs := map[string]bool{}
	for key, text := range labels {
		value, err := strconv.ParseUint(key, 10, 8)
		if err != nil || value == 0 || strconv.FormatUint(value, 10) != key {
			return nil, dicomInvalid("the names in labels are label values, 1 to 255; 0 is the background")
		}
		label, slug, err := dicomMaskNames(text, "")
		if err != nil {
			return nil, dicomEntryError("label "+key, err)
		}
		if slugs[slug] {
			return nil, dicomInvalid("two labels are too much alike to give two masks a key each")
		}
		slugs[slug] = true
		q.labels = append(q.labels, dicomMaskLabelOf{uint8(value), label, slug})
	}
	slices.SortFunc(q.labels, func(a, b dicomMaskLabelOf) int { return int(a.value) - int(b.value) })
	return q, nil
}

func (s *Server) handleDicomMask(w http.ResponseWriter, r *http.Request) {
	liftWriteDeadline(w, r)
	upload := &dicomMaskUpload{s: s, w: w}
	defer upload.close()
	serveDicom(s, w, r, dicomEndpoint[*dicomMaskImport, *dicomMaskImportResponse]{
		method: http.MethodPost, decode: upload.receive, run: s.importDicomMasks, write: writeDicomCreated[*dicomMaskImportResponse], writes: true,
	})
}

// importDicomMasks stores one mask per label of a received form, which holds an
// import slot (dicomMaskUpload.receive).
func (s *Server) importDicomMasks(ctx context.Context, req *dicomMaskImport) (*dicomMaskImportResponse, error) {
	// The limits on writes: the access gate cannot apply them, because it does
	// not read a form.
	ctx, release, err := s.admitRequest(ctx, PermWrite)
	if err != nil {
		return nil, err
	}
	defer release()
	_, batch, err := s.maskVolumeSize(ctx, req)
	if err != nil {
		return nil, err
	}
	// Held from the first batch to the last, so that an import does not end in
	// the middle for lack of memory.
	memory := &dicomMemory{}
	defer memory.release()
	resp := &dicomMaskImportResponse{Masks: []*dicomMaskAnswer{}, Problems: []dicomMaskProblem{}}
	for labels := range slices.Chunk(req.labels, batch) {
		if err := s.importMaskBatch(ctx, req, labels, memory, resp); err != nil {
			return nil, err
		}
	}
	return resp, nil
}

// importMaskBatch reads the volume once and stores the masks of some labels.
func (s *Server) importMaskBatch(ctx context.Context, req *dicomMaskImport, labels []dicomMaskLabelOf, memory *dicomMemory, resp *dicomMaskImportResponse) error {
	var masks []*dicomNewMask
	err := s.readDicomSeries(ctx, req.Collection, req.Key, func(series *dicomSeries) (err error) {
		if err := memory.reserve(ctx, series.splitBytes(len(labels)), errDicomMasksTooLarge); err != nil {
			return err
		}
		masks, err = series.splitLabels(ctx, req.volume, labels)
		return err
	})
	if err != nil {
		return err
	}
	for i, n := range masks {
		if n.stats.Voxels == 0 {
			resp.Problems = append(resp.Problems, dicomMaskProblem{int(labels[i].value), n.label, "the volume has no voxel with this value"})
			continue
		}
		answer, err := s.storedDicomMask(ctx, req.Collection, req.Key, n)
		if err != nil {
			return err
		}
		resp.Masks = append(resp.Masks, answer)
	}
	return nil
}

// splitLabels makes and measures one mask per label, empty ones included.
func (d *dicomSeries) splitLabels(ctx context.Context, file io.ReadSeeker, labels []dicomMaskLabelOf) ([]*dicomNewMask, error) {
	if err := d.checkHU(); err != nil {
		return nil, err
	}
	volume, compressed, err := openMaskVolume(file, d.sliceValues()*int64(len(d.manifest.Slices)))
	if err != nil {
		return nil, err
	}
	values := make([]uint8, len(labels))
	for i := range labels {
		values[i] = labels[i].value
	}
	split, err := segment.FromLabels(dicomDims(d.manifest), volume, values)
	switch {
	case errors.Is(err, segment.ErrLabelSize):
		return nil, dicomInvalid("%s", strings.TrimPrefix(err.Error(), "segment: "))
	case err != nil && compressed:
		return nil, errDicomMaskGzip
	case err != nil:
		return nil, err
	}
	masks := make([]*dicomNewMask, len(labels))
	for i, l := range labels {
		masks[i] = &dicomNewMask{label: l.label, slug: l.slug, method: dicomMaskImported, mask: split[l.value]}
		if err := d.measureMask(ctx, masks[i]); err != nil {
			return nil, err
		}
	}
	return masks, nil
}

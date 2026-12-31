package main

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/volume"
)

// POST /v1/dicom/segment and the dicom_segment tool: grow a region from seeds,
// find an organ (dicom_locate.go) or take a dense focus (dicom_focus.go),
// measure it and store it as a mask of the series.

const dicomMaxSeeds = 16

// errDicomNotCalibrated: a range of HU means nothing in such a series.
var errDicomNotCalibrated = dicomErrorf(http.StatusConflict, "the values of this series are not calibrated")

// dicomSeed is a voxel of the wanted structure, counted from 0.
type dicomSeed struct {
	Slice  int `json:"slice"`
	Row    int `json:"row"`
	Column int `json:"column"`
}

// dicomSegmentRequest names a series and says what to grow in it.
type dicomSegmentRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	// Organ is one of package locate, in place of seeds and values.
	Organ string `json:"organ,omitempty"`
	// Focus is a dense focus of another mask, in place of seeds and values.
	Focus *dicomFocusRequest `json:"focus,omitempty"`
	// Prefer says whose outline of Organ is wanted: builtin, the default, or
	// segmenter (dicom_segment_organ.go).
	Prefer string `json:"prefer,omitempty"`
	// Label may be left out with Organ and Focus.
	Label string `json:"label,omitempty"`
	// Name makes the key of the mask, in place of the label.
	Name  string      `json:"name,omitempty"`
	Seeds []dicomSeed `json:"seeds,omitempty"`
	// HuMin and HuMax, both included, or Tolerance around the values at the
	// seeds.
	HuMin     *int `json:"huMin,omitempty"`
	HuMax     *int `json:"huMax,omitempty"`
	Tolerance *int `json:"tolerance,omitempty"`
	// Slices and Box limit the region.
	Slices        *dicomRange `json:"slices,omitempty"`
	Box           *dicomBox   `json:"box,omitempty"`
	OpeningRadius int         `json:"openingRadius,omitempty"`
	// MaxVoxels is the size at which the region is refused; 0 is the largest.
	MaxVoxels int64 `json:"maxVoxels,omitempty"`

	slug string // set by validate
	// search is shared by the organs of one request, sacrum the place where the
	// sacrum begins; both are set by the server.
	search *dicomOrganSearch
	sacrum *locate.Endplate
}

func (q *dicomSegmentRequest) collectionName() string { return q.Collection }

func (*dicomSegmentRequest) action() string { return "segment" }

func (q *dicomSegmentRequest) validate() (err error) {
	if err := cmp.Or(checkDicomSeries(q.Collection, q.Key), checkDicomText("name", q.Name, dicomMaxLabel, false)); err != nil {
		return err
	}
	if err := q.checkPrefer(); err != nil {
		return err
	}
	if q.Focus != nil {
		return q.checkFocus()
	}
	if q.Organ != "" {
		if err := q.checkOrgan(); err != nil {
			return err
		}
	}
	if q.Label, q.slug, err = dicomMaskNames(q.Label, q.Name); err != nil {
		return err
	}
	if q.Organ != "" {
		return nil
	}
	if len(q.Seeds) == 0 || len(q.Seeds) > dicomMaxSeeds {
		return dicomInvalid("seeds must hold 1 to %d voxels", dicomMaxSeeds)
	}
	if q.OpeningRadius < 0 || q.OpeningRadius > segment.MaxOpeningRadius {
		return dicomInvalid("openingRadius must be 0 to %d", segment.MaxOpeningRadius)
	}
	if q.MaxVoxels < 0 || q.MaxVoxels > segment.DefaultMaxVoxels {
		return dicomInvalid("maxVoxels must be 1 to %d", segment.DefaultMaxVoxels)
	}
	return cmp.Or(q.checkValues(), q.Slices.check("slices", volume.MaxSlices), q.Box.check("box"))
}

// checkValues requires one of the two ways to say which values belong to the
// region.
func (q *dicomSegmentRequest) checkValues() error {
	switch {
	case (q.HuMin != nil || q.HuMax != nil) == (q.Tolerance != nil):
		return dicomInvalid("give either huMin and huMax, or tolerance")
	case q.Tolerance != nil:
		if *q.Tolerance < 1 || *q.Tolerance > math.MaxInt16 {
			return dicomInvalid("tolerance must be 1 to %d", math.MaxInt16)
		}
	case q.HuMin == nil || q.HuMax == nil:
		return dicomInvalid("huMin and huMax go together")
	case *q.HuMin > *q.HuMax || *q.HuMin < math.MinInt16 || *q.HuMax > math.MaxInt16:
		return dicomInvalid("huMin must not exceed huMax, and both lie in %d..%d", math.MinInt16, math.MaxInt16)
	}
	return nil
}

func (s *Server) handleDicomSegment(w http.ResponseWriter, r *http.Request) {
	// A large series takes longer than the write timeout, which began with the
	// request: this one covers the deadline of the work.
	liftWriteDeadline(w, r)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(dicomSegmentDeadline + dicomSegmentAnswerTime))
	serveDicom(s, w, r, dicomEndpoint[*dicomSegmentRequest, *dicomMaskAnswer]{
		method: http.MethodPost, decode: decodeDicomSegment, run: s.dicomSegment, write: writeDicomCreated[*dicomMaskAnswer], writes: true,
	})
}

func decodeDicomSegment(r *http.Request) (*dicomSegmentRequest, error) {
	req := &dicomSegmentRequest{}
	return req, decodeDicomBody(r, req)
}

// dicomSegment grows, measures and stores the region of a validated request,
// within dicomSegmentDeadline. It holds the memory for it until it is stored.
func (s *Server) dicomSegment(ctx context.Context, req *dicomSegmentRequest) (*dicomMaskAnswer, error) {
	ctx, cancel, explain := limitSegmentTime(ctx)
	defer cancel()
	memory := &dicomMemory{}
	defer memory.release()
	if req.Focus != nil {
		focus, err := s.extractFocus(ctx, req, memory)
		if err != nil {
			return nil, explain(err)
		}
		return s.storedDicomMask(ctx, req.Collection, req.Key, focus)
	}
	if req.Organ != "" {
		answer, err := s.segmentOrgan(ctx, req, memory)
		return answer, explain(err)
	}
	var grown *dicomNewMask
	err := s.readDicomSeries(ctx, req.Collection, req.Key, func(series *dicomSeries) (err error) {
		grown, err = series.grow(ctx, req, memory)
		return err
	})
	if err != nil {
		return nil, explain(err)
	}
	return s.storedDicomMask(ctx, req.Collection, req.Key, grown)
}

// grow finds the region and measures it. It reserves the memory it needs first.
func (d *dicomSeries) grow(ctx context.Context, req *dicomSegmentRequest, memory *dicomMemory) (*dicomNewMask, error) {
	if err := d.checkHU(); err != nil {
		return nil, err
	}
	part, err := newDicomSeriesPart(d.manifest, req.Slices, req.Box)
	if err != nil {
		return nil, err
	}
	if err := memory.reserve(ctx, d.growBytes(part.slices, req.OpeningRadius), errDicomSegmentTooLarge); err != nil {
		return nil, err
	}
	reader, padding := d.maskReader()
	options := segment.Options{
		Min: derefInt(req.HuMin, 0), Max: derefInt(req.HuMax, 0), Tolerance: derefInt(req.Tolerance, 0),
		Box:     segment.Box{Slices: segment.Range(part.slices), Rows: segment.Range(part.rows), Columns: segment.Range(part.columns)},
		Padding: padding, OpeningRadius: req.OpeningRadius, MaxVoxels: req.MaxVoxels,
	}
	for _, seed := range req.Seeds {
		options.Seeds = append(options.Seeds, segment.Voxel(seed))
	}
	mask, report, err := segment.Grow(ctx, dicomDims(d.manifest), reader, options)
	if err != nil {
		return nil, dicomGrowError(err, report)
	}
	n := &dicomNewMask{
		label: req.Label, slug: req.slug, method: dicomMaskGrown, mask: mask,
		report: &report, openingRadius: req.OpeningRadius, seeds: req.Seeds,
	}
	return n, d.measureMask(ctx, n)
}

// dicomGrowError turns an error of package segment into a refusal. One of the
// series itself is returned as it is.
func dicomGrowError(err error, report segment.Report) error {
	text := strings.TrimPrefix(err.Error(), "segment: ")
	if errors.Is(err, segment.ErrUnbounded) {
		return &dicomError{
			status:  http.StatusConflict,
			message: text + "; narrow the values, limit the region with slices and box, or raise openingRadius",
			detail:  map[string]any{"report": report},
		}
	}
	if errors.Is(err, segment.ErrTooLarge) {
		return errDicomSegmentTooLarge
	}
	for _, refused := range []error{segment.ErrOptions, segment.ErrSeedOutside, segment.ErrSeedOutOfRange, segment.ErrSeedRemoved} {
		if errors.Is(err, refused) {
			return dicomInvalid("%s", text)
		}
	}
	return err
}

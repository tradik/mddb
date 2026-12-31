package main

import (
	"cmp"
	"context"
	"net/http"

	"mddb/internal/imgcompare"
	"mddb/internal/volume"
)

// POST /v1/dicom/compare and the dicom_compare tool: the values of one
// subject's series across dates. The answer is imgcompare.Result.

// dicomMaxChangePercent bounds minChangePercent.
const dicomMaxChangePercent = 10_000

// dicomCompareRequest selects the series either by subject, body part and
// modality, or by their keys.
type dicomCompareRequest struct {
	Collection string   `json:"collection"`
	SubjectID  string   `json:"subjectId,omitempty"`
	BodyPart   string   `json:"bodyPart,omitempty"`
	Modality   string   `json:"modality,omitempty"`
	Series     []string `json:"series,omitempty"`
	// Label compares the masks with this label instead of whole series, one
	// mask per series (dicom_compare_masks.go).
	Label string `json:"label,omitempty"`
	// Baseline is a series key or a study date (YYYY-MM-DD); empty means the
	// first usable series. One that names no selected series is an error.
	Baseline string `json:"baseline,omitempty"`
	// Intervals hold min <= value < max; empty means
	// imgcompare.DefaultIntervals, whose last one includes its max.
	Intervals []imgcompare.Interval `json:"intervals,omitempty"`
	// Regions limit what is measured in single series.
	Regions []dicomRegion `json:"regions,omitempty"`
	// MinChangePercent is the threshold used while the history is too short
	// for a band.
	MinChangePercent *float64 `json:"minChangePercent,omitempty"`
}

// dicomRegion is the part of one series that is measured. The studies are not
// aligned, so each series has its own.
type dicomRegion struct {
	Key    string      `json:"key"`
	Slices *dicomRange `json:"slices,omitempty"`
	Box    *dicomBox   `json:"box,omitempty"`
}

func (q *dicomCompareRequest) validate() error {
	if q.Collection == "" {
		return dicomInvalid("missing collection")
	}
	if err := cmp.Or(q.checkSelection(), q.checkLabel()); err != nil {
		return err
	}
	if err := checkDicomText("baseline", q.Baseline, dicomMaxKeyLength, false); err != nil {
		return err
	}
	if err := checkDicomIntervals(q.Intervals); err != nil {
		return err
	}
	if err := q.checkRegions(); err != nil {
		return err
	}
	if p := q.MinChangePercent; p != nil && (!dicomFinite(*p) || *p <= 0 || *p > dicomMaxChangePercent) {
		return dicomInvalid("minChangePercent must be above 0 and at most %d", dicomMaxChangePercent)
	}
	if q.MinChangePercent == nil {
		q.MinChangePercent = new(float64(imgcompare.DefaultMinChangePercent))
	}
	return nil
}

func (q *dicomCompareRequest) checkSelection() error {
	if len(q.Series) == 0 {
		return checkDicomSubject(q.SubjectID, q.BodyPart, q.Modality, true)
	}
	if q.SubjectID != "" || q.BodyPart != "" || q.Modality != "" {
		return dicomInvalid("give either series, or subjectId with bodyPart and modality")
	}
	if len(q.Series) < 2 || len(q.Series) > dicomMaxComparedSeries {
		return dicomInvalid("series must list 2 to %d keys", dicomMaxComparedSeries)
	}
	return checkDicomKeys("series", q.Series)
}

func (q *dicomCompareRequest) checkRegions() error {
	if len(q.Regions) > dicomMaxComparedSeries {
		return dicomInvalid("at most %d regions", dicomMaxComparedSeries)
	}
	keys := make([]string, 0, dicomMaxComparedSeries)
	for _, region := range q.Regions {
		keys = append(keys, region.Key)
		if err := region.Slices.check("regions.slices", volume.MaxSlices); err != nil {
			return err
		}
		if err := region.Box.check("regions.box"); err != nil {
			return err
		}
	}
	return checkDicomKeys("regions", keys)
}

// checkDicomKeys verifies a list of series keys, which must not repeat.
func checkDicomKeys(name string, keys []string) error {
	seen := map[string]bool{}
	for i, key := range keys {
		if err := checkDicomText("key", key, dicomMaxKeyLength, true); err != nil {
			return dicomInvalid("%s[%d]: %v", name, i, err)
		}
		if seen[key] {
			return dicomInvalid("%s[%d] repeats an earlier key", name, i)
		}
		seen[key] = true
	}
	return nil
}

func (s *Server) handleDicomCompare(w http.ResponseWriter, r *http.Request) {
	// Reading many series can take longer than the server's write timeout. The
	// work ends with the request's context when the client goes away.
	liftWriteDeadline(w, r)
	serveDicom(s, w, r, dicomEndpoint[*dicomCompareRequest, *imgcompare.Result]{
		method: http.MethodPost, decode: decodeDicomCompare, run: s.dicomCompare, write: writeDicomJSON[*imgcompare.Result],
	})
}

func decodeDicomCompare(r *http.Request) (*dicomCompareRequest, error) {
	req := &dicomCompareRequest{}
	return req, decodeDicomBody(r, req)
}

// dicomCompare measures the selected series of a validated request and
// compares them.
func (s *Server) dicomCompare(ctx context.Context, q *dicomCompareRequest) (*imgcompare.Result, error) {
	selected, err := s.selectDicomSeries(ctx, q)
	if err != nil {
		return nil, err
	}
	if err := selected.applyRegions(q.Regions); err != nil {
		return nil, err
	}
	measure, values, reference := s.measureDicomSeries, imgcompare.ValuesBoth, dicomCaveatReference
	if q.Label != "" {
		if err := selected.useMasks(q.Baseline); err != nil {
			return nil, err
		}
		measure, values, reference = s.measureDicomMasks, imgcompare.ValuesFraction, dicomCaveatMaskReference
	}
	if err := measure(ctx, q.Collection, selected.series, newDicomCountRanges(q.Intervals)); err != nil {
		return nil, err
	}
	points := make([]imgcompare.Series, len(selected.series))
	for i, c := range selected.series {
		points[i] = c.point
	}
	result := imgcompare.Compare(points, imgcompare.Options{
		Baseline: selected.baseline, MinChangePercent: *q.MinChangePercent, Intervals: q.Intervals, Values: values,
	})
	if result.Summary.ValuesCompared {
		result.Summary.Caveats = append(result.Summary.Caveats, reference)
	}
	if q.Label != "" {
		selected.caveats = append(selected.caveats, selected.maskCaveats(result.Points)...)
		limits, err := s.compareOutlines(ctx, q.Collection, selected, result.Points)
		if err != nil {
			return nil, err
		}
		selected.caveats = append(selected.caveats, limits...)
	}
	result.Summary.Caveats = append(result.Summary.Caveats, selected.caveats...)
	return &result, nil
}

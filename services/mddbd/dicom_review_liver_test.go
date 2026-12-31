package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"mddb/internal/locate"
	"mddb/internal/phantom"
	"mddb/internal/review"
)

// livStore stores a scan of S1 with marks of the organs, which are those of the
// phantom whatever their density, and returns the mask of the liver.
func livStore(t *testing.T, s *Server, key, date string, b *phantom.Body, meta map[string]string, organs ...string) string {
	t.Helper()
	b.Low, b.High = -120, 80
	scan := b.Scan(phantom.Supine, 2, 3, 150)
	c := phaScan(scan)
	c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID], c.meta[metaParent], c.meta[dicomMetaKvp] = date, "S1", "dicom/"+date, "120"
	for k, v := range meta {
		c.meta[k] = v
	}
	c.store(t, s, "docs", key)
	for _, organ := range append(organs, phantom.Liver) {
		label := dicomOrganLabels[locate.Organ(organ)]
		s3StoreMask(t, s, "docs", key, label, func(slice, row, column int) bool {
			return phantom.Organs[organ].Holds(scan.Origin[0]+float64(column)*2, scan.Origin[1]+float64(row)*2, scan.Origin[2]+float64(slice)*3)
		})
	}
	return dicomMaskKey(key, "liver")
}

func livBody(liver float64) *phantom.Body {
	b := phantom.Plain()
	b.Density[phantom.Liver] = liver
	return b
}

func livAsk(t *testing.T, s *Server, key, more string) *dicomLiverDensity {
	t.Helper()
	a := revAsk(t, s, key, dicomMaskKey(key, "liver"), more)
	if a.LiverDensity == nil || !slices.Contains(a.Caveats, dicomCaveatLiverDensity) {
		t.Fatalf("%+v", a)
	}
	return a.LiverDensity
}

func TestDicomLiverDensity(t *testing.T) {
	s := dicomTestServer(t)
	livStore(t, s, serKey, "2025-01-10", livBody(58), nil, phantom.Spleen, phantom.LeftKidney)
	livStore(t, s, regLater, "2025-07-10", livBody(30), map[string]string{dicomMetaKvp: "100"}, phantom.Spleen, phantom.LeftKidney)

	usual := livAsk(t, s, serKey, "")
	if usual.ContrastLimitsDensity || usual.Contrast != dicomContrastNo || len(usual.Suggestions) != 0 || len(usual.Parts) != 4 ||
		usual.PartSpreadHu > 3 || *usual.LiverMinusSpleenHu < 7 || *usual.LiverToSpleenRatio < 1.1 || *usual.Kvp != 120 {
		t.Errorf("%+v", usual)
	}
	low := livAsk(t, s, regLater, "")
	if len(low.Suggestions) != 1 || low.Suggestions[0].Suggestion != review.SuggestLowLiver || len(low.Suggestions[0].Reasons) != 2 || low.Suggestions[0].Part != "" {
		t.Errorf("%+v", low.Suggestions)
	}
	if len(low.Dates) != 2 || !low.Dates[1].Current || len(low.Changes) != 1 {
		t.Fatalf("%+v", low)
	}
	c := low.Changes[0]
	if c.MeanDifferenceHu > -25 || *c.LiverMinusSpleenDifferenceHu > -25 || !c.KvpDiffers || !slices.Equal(c.Limits, []string{dicomLimitKvp}) {
		t.Errorf("%+v", c)
	}
	if own := livAsk(t, s, regLater, `,"liverMinMeanHu":20,"liverMaxBelowSpleenHu":50`); len(own.Suggestions) != 0 || own.Rules.LiverMinMeanHu != 20 {
		t.Errorf("%+v", own)
	}
	rec := mskCall(t, s, "/v1/dicom/review", "application/json", `{"collection":"docs","key":"`+serKey+`","mask":"x","liverMinMeanHu":900}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "liverMinMeanHu") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestDicomLiverDensityWithContrast(t *testing.T) {
	for name, c := range map[string]struct {
		body     *phantom.Body
		fact     string
		organs   []string
		contrast string
		reason   string
	}{
		"the kidney shows it":  {phantom.Contrasted(), "no", []string{phantom.LeftKidney}, "yes", dicomLiverContrastKidney},
		"the spleen shows it":  {phantom.Contrasted(), "no", []string{phantom.Spleen}, "yes", dicomLiverContrastSpleen},
		"the study says so":    {livBody(30), "yes", nil, "yes", dicomLiverContrastFact},
		"nobody knows":         {livBody(30), "unknown", nil, "unknown", dicomLiverContrastUnknown},
		"the kidney shows not": {livBody(30), "unknown", []string{phantom.LeftKidney}, "no", ""},
		"the study says not":   {livBody(30), "no", nil, "no", ""},
	} {
		s := dicomTestServer(t)
		livStore(t, s, serKey, "2025-01-10", c.body, map[string]string{dicomMetaContrast: c.fact}, c.organs...)
		got := livAsk(t, s, serKey, "")
		if got.Contrast != c.contrast || got.ContrastReason != c.reason || got.ContrastLimitsDensity != (c.reason != "") ||
			(len(got.Suggestions) == 0) != got.ContrastLimitsDensity || got.MeanHu == 0 {
			t.Errorf("%s: %+v", name, got)
		}
		if hasSpleen := slices.Contains(c.organs, phantom.Spleen); (got.Spleen != nil) != hasSpleen || (got.LiverMinusSpleenHu != nil) != hasSpleen {
			t.Errorf("%s: %+v", name, got.Spleen)
		}
	}
	change := liverChange(&dicomLiverAtDate{}, &dicomLiverAtDate{dicomLiverValues: dicomLiverValues{ContrastLimitsDensity: true}})
	if !slices.Equal(change.Limits, []string{dicomLimitKvp, dicomLimitContrast}) || change.LiverMinusSpleenDifferenceHu != nil {
		t.Errorf("%+v", change)
	}
}

// livUneven is a liver whose upper right part is less dense.
func livUneven() *phantom.Body {
	b := phantom.Plain()
	corner := phantom.Ellipsoid{Centre: [3]float64{-150, -55, 100}, Radius: [3]float64{105, 150, 100}}
	b.Extra = func(x, y, z float64) (float64, bool) {
		return 25, corner.Holds(x, y, z) && phantom.Organs[phantom.Liver].Holds(x, y, z)
	}
	return b
}

func TestDicomLiverDensityOfAnUnevenLiver(t *testing.T) {
	s := dicomTestServer(t)
	livStore(t, s, serKey, "2025-01-10", livUneven(), map[string]string{dicomMetaContrast: "no"})
	got := livAsk(t, s, serKey, "")
	if len(got.Suggestions) != 1 || got.Suggestions[0].Part != "upperRight" || got.PartSpreadHu < 25 {
		t.Errorf("%+v", got)
	}
}

func TestDicomLiverDensityWithoutItsData(t *testing.T) {
	s := dicomTestServer(t)
	livStore(t, s, serKey, "2025-01-10", livBody(58), nil, phantom.Spleen, phantom.LeftKidney)
	livStore(t, s, regLater, "2025-07-10", livBody(58), nil)
	small := s3StoreMask(t, s, "docs", serKey, "Liver", func(slice, row, column int) bool {
		return slice < 4 && row > 60 && row < 65 && column > 60 && column < 65
	})
	a := revAsk(t, s, serKey, small, "")
	if a.LiverDensity != nil || !slices.Contains(a.Caveats, dicomCaveatLiverSmall) {
		t.Errorf("%+v", a.LiverDensity)
	}
	// The other date, now too small, is left out; so is a spleen of that size.
	if got := livAsk(t, s, regLater, ""); len(got.Dates) != 1 || got.Spleen != nil {
		t.Errorf("%+v", got)
	}
	tiny := s3StoreMask(t, s, "docs", regLater, "Spleen", func(slice, row, column int) bool { return slice < 2 && row == 60 && column < 65 && column > 60 })
	if got := livAsk(t, s, regLater, ""); got.Spleen != nil || tiny == "" {
		t.Errorf("%+v", got.Spleen)
	}
	first := livStore(t, s, serKey, "2025-01-10", livBody(58), nil, phantom.Spleen, phantom.LeftKidney)
	mask, err := s.loadDicomMask(t.Context(), "docs", first)
	if err != nil {
		t.Fatal(err)
	}
	q := revRequest(t, serKey, first)
	revSweep(t, 1, func(ctx context.Context) error {
		memory := revMemory(t)
		defer memory.release()
		_, err := s.liverReview(ctx, q, &mask.dicomMaskInfo, []*dicomReviewDate{
			{mask: &dicomMaskInfo{Key: dicomMaskKey(regLater, "liver"), SeriesKey: regLater}}, {mask: &mask.dicomMaskInfo, current: true}}, memory)
		return err
	})
	closeStorage(t, s, "docs")
	if _, err := s.liverReview(t.Context(), q, &mask.dicomMaskInfo, nil, revMemory(t)); err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

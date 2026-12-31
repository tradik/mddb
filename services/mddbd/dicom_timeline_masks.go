package main

import (
	"mddb/internal/segmenter"
	"mddb/internal/storage"
	"mddb/internal/volume"
)

// dicomTimelineMask is a mask of a series: a part of it, such as an organ,
// that a caller extracted.
type dicomTimelineMask struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Method is regionGrow, denseFocus, imported, or spineAnalysis, aortaAnalysis or
	// bodyAnalysis.
	Method     string `json:"method"`
	VoxelCount int64  `json:"voxelCount"`
	// VolumeMm3 is absent when the size of a voxel is not known.
	VolumeMm3 *float64 `json:"volumeMm3,omitempty"`
	MeanHu    float64  `json:"meanHu"`
	// Uncertainty is that of volumeMm3, meanHu and maxDiameterMm of the focus;
	// absent for masks of an older server.
	Uncertainty  dicomErrors `json:"uncertainty,omitempty"`
	ReviewStatus string      `json:"reviewStatus"`
	// HuMin, HuMax and OpeningRadius are how the region was grown; absent for
	// an imported mask.
	HuMin         *int `json:"huMin,omitempty"`
	HuMax         *int `json:"huMax,omitempty"`
	OpeningRadius *int `json:"openingRadius,omitempty"`
	// Organ, Located, Confidence and Incomplete say how the server found an
	// organ; absent for other masks.
	Organ      string   `json:"organ,omitempty"`
	Located    string   `json:"located,omitempty"`
	Confidence *float64 `json:"confidence,omitempty"`
	Incomplete bool     `json:"incomplete,omitempty"`
	// SizeMm is the extent along the columns, rows and slices; absent when the
	// size of a voxel is not known and for masks of an older server.
	SizeMm []float64 `json:"sizeMm,omitempty"`
	// Source is builtin, segmenter, seeds or imported. For segmenter, Model names
	// what made the mask, SegmentedAt says when, and Structure what it shows.
	Source      string           `json:"source"`
	Model       *segmenter.Model `json:"model,omitempty"`
	SegmentedAt string           `json:"segmentedAt,omitempty"`
	Structure   string           `json:"structure,omitempty"`
	// Current is false when reports use another outline of the same organ and
	// series. CurrentSince is when a clinician chose this one.
	Current      bool   `json:"current"`
	CurrentSince string `json:"currentSince,omitempty"`
	// Focus is set for a dense focus of another mask.
	Focus *dicomMaskFocus `json:"focus,omitempty"`
	// Stale: the series changed after the mask was made, so the mask cannot be
	// used any more.
	Stale bool `json:"stale"`
}

// addStoredState adds what is decided from the pixels: whether a person could
// be recognized, whether the descriptions still fit, and the finished masks among the mask documents of the series,
// which cannot be used without readable pixels either.
func (s *Server) addStoredState(collection string, doc *storage.Doc, series *dicomTimelineSeries, masks, descriptions []storage.Doc) {
	var pixels *volume.Manifest
	if series.HasPixels || len(masks)+len(descriptions) > 0 {
		if reader, err := s.openVolume(collection, doc.ID); err == nil {
			pixels = &reader.manifest
			series.Recognizable = volumeRecognizable(pixels)
		}
	}
	series.Masks = timelineMasks(finishedDicomMasks(masks), pixels)
	series.Descriptions = timelineDescriptions(descriptions, pixels)
}

// timelineMasks describes the masks of a series; pixels is nil when they
// cannot be read.
func timelineMasks(masks []dicomMaskInfo, pixels *volume.Manifest) []dicomTimelineMask {
	for i := range masks {
		masks[i].stale = pixels == nil || masks[i].checkSeries(pixels) != nil
	}
	out, replaced := make([]dicomTimelineMask, len(masks)), replacedOutlines(masks)
	for i := range masks {
		m := &masks[i]
		out[i] = dicomTimelineMask{
			Key: m.Key, Label: m.Label, Method: m.Method, VoxelCount: m.VoxelCount, VolumeMm3: m.VolumeMm3, MeanHu: m.MeanHu,
			Uncertainty: m.Errors.answer(), SizeMm: m.SizeMm, Focus: m.Focus, ReviewStatus: m.ReviewStatus, Stale: m.stale,
			Source: m.source(), Model: m.model(), Current: !replaced[m.Key], CurrentSince: m.CurrentSince,
		}
		if m.Made != nil {
			out[i].SegmentedAt, out[i].Structure, out[i].Confidence, out[i].Incomplete = m.Made.At, m.Made.Structure, m.Confidence, m.Incomplete
		}
		if m.Organ != "" {
			out[i].Organ, out[i].Located, out[i].Confidence, out[i].Incomplete = m.Organ, m.located(), m.Confidence, m.Incomplete
		}
		if g := m.Grown; g != nil {
			out[i].HuMin, out[i].HuMax, out[i].OpeningRadius = &g.HuMin, &g.HuMax, &g.OpeningRadius
		}
	}
	return out
}

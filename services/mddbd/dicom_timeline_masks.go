package main

import (
	"mddb/internal/storage"
	"mddb/internal/volume"
)

// dicomTimelineMask is a mask of a series: a part of it, such as an organ,
// that a caller extracted.
type dicomTimelineMask struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Method is regionGrow or imported.
	Method     string `json:"method"`
	VoxelCount int64  `json:"voxelCount"`
	// VolumeMm3 is absent when the size of a voxel is not known.
	VolumeMm3    *float64 `json:"volumeMm3,omitempty"`
	MeanHu       float64  `json:"meanHu"`
	ReviewStatus string   `json:"reviewStatus"`
	// HuMin, HuMax and OpeningRadius are how the region was grown; absent for
	// an imported mask.
	HuMin         *int `json:"huMin,omitempty"`
	HuMax         *int `json:"huMax,omitempty"`
	OpeningRadius *int `json:"openingRadius,omitempty"`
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
	out := make([]dicomTimelineMask, len(masks))
	for i := range masks {
		m := &masks[i]
		out[i] = dicomTimelineMask{
			Key: m.Key, Label: m.Label, Method: m.Method, VoxelCount: m.VoxelCount, VolumeMm3: m.VolumeMm3, MeanHu: m.MeanHu,
			ReviewStatus: m.ReviewStatus, Stale: pixels == nil || m.checkSeries(pixels) != nil,
		}
		if g := m.Grown; g != nil {
			out[i].HuMin, out[i].HuMax, out[i].OpeningRadius = &g.HuMin, &g.HuMax, &g.OpeningRadius
		}
	}
	return out
}

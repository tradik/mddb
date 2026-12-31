package main

import (
	"context"
	"net/http"

	"mddb/internal/segment"
	"mddb/internal/volume"
)

// Masks in the endpoints that read a series: measure, image and surface take
// the key of a mask as their optional mask parameter. A nil *dicomMask stands
// for a request without one.

var errDicomMaskOfOther = dicomErrorf(http.StatusBadRequest, "this mask belongs to another series")

// dicomMaxMaskKeyLength bounds the key of a mask: that of its series and the
// name.
const dicomMaxMaskKeyLength = dicomMaxKeyLength + len("/masks/") + dicomMaxLabel

// dicomUsedMask says inside which mask an answer was measured.
type dicomUsedMask struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Method is regionGrow, denseFocus or imported.
	Method string `json:"method"`
	// VoxelCount and VolumeMm3 are those of the whole mask, whatever part of
	// it was measured. VolumeMm3 is absent when the size of a voxel is not
	// known.
	VoxelCount   int64    `json:"voxelCount"`
	VolumeMm3    *float64 `json:"volumeMm3,omitempty"`
	ReviewStatus string   `json:"reviewStatus"`
}

func checkDicomMaskKey(key string) error {
	return checkDicomText("mask", key, dicomMaxMaskKeyLength, false)
}

// seriesMask loads the mask a request names for a series, nil when it names
// none.
func (s *Server) seriesMask(ctx context.Context, collection, seriesKey, maskKey string) (*dicomMask, error) {
	if maskKey == "" {
		return nil, nil
	}
	mask, err := s.loadDicomMask(ctx, collection, maskKey)
	if err != nil {
		return nil, err
	}
	if mask.SeriesKey != seriesKey {
		return nil, errDicomMaskOfOther
	}
	return mask, nil
}

// fits checks a loaded mask against the series that was opened after it.
func (m *dicomMask) fits(series *volume.Manifest) error {
	if m == nil {
		return nil
	}
	return m.checkSeries(series)
}

func (m *dicomMask) bits() *segment.Mask {
	if m == nil {
		return nil
	}
	return m.Mask
}

// used describes the mask in an answer about the series.
func (m *dicomMask) used(series *volume.Manifest) *dicomUsedMask {
	if m == nil {
		return nil
	}
	voxels := m.Mask.Count()
	used := &dicomUsedMask{Key: m.Key, Label: m.Label, Method: m.Method, VoxelCount: voxels, ReviewStatus: m.ReviewStatus}
	if size := dicomVoxelVolume(series); size != nil {
		used.VolumeMm3 = new(float64(voxels) * *size)
	}
	return used
}

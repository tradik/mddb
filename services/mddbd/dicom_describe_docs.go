package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"

	"mddb/internal/dicom"
	"mddb/internal/storage"
	"mddb/internal/volume"
)

// The document of a description, {seriesKey}/descriptions/{id}: its content is
// what the model wrote, its metadata what the model got.

// dicomDescribeDisclaimer is stored and shown with every description.
const dicomDescribeDisclaimer = "Written by a language model from selected images. A draft for review by a qualified person; not a diagnosis."

// dicomNewDescription is a text that is not stored yet.
type dicomNewDescription struct {
	text, model, language string
	indexes               []int
	window                dicom.Window
	// digest names the slices of the series (dicomSeriesDigest).
	digest string
	// warning goes into the answer only.
	warning string
	// orientation is standard or unknown (dicom_reading_layout.go).
	orientation string
}

// dicomDescribeResponse is the answer of POST /v1/dicom/describe.
type dicomDescribeResponse struct {
	Description dicomDescriptionAnswer `json:"description"`
}

// dicomDescriptionAnswer is a description that was just stored.
type dicomDescriptionAnswer struct {
	dicomDescriptionInfo

	SeriesKey string `json:"seriesKey"`
	// Warning says what is not known about the images that were sent.
	Warning string `json:"warning,omitempty"`
}

// dicomDescriptionInfo is a stored description.
type dicomDescriptionInfo struct {
	Key   string `json:"key"`
	Text  string `json:"text"`
	Model string `json:"model"`
	// SliceIndexes are the images the model got, counted from 0.
	SliceIndexes []int             `json:"sliceIndexes"`
	Window       dicomWindowAnswer `json:"window"`
	// CreatedAt is in Unix seconds.
	CreatedAt int64  `json:"createdAt"`
	Language  string `json:"language"`
	// Orientation is standard when the model got the images with anterior or the
	// head at the top and the patient's right on the left, else unknown: then
	// left and right in the text mean nothing.
	Orientation  string `json:"orientation"`
	ReviewStatus string `json:"reviewStatus"`
	Disclaimer   string `json:"disclaimer"`
	// Stale: the series changed after the description was made.
	Stale bool `json:"stale"`
}

type dicomWindowAnswer struct {
	Center float64 `json:"center"`
	Width  float64 `json:"width"`
}

// newDescriptionID names a description. The time comes first, so that keys sort
// by age.
func newDescriptionID() string {
	return fmt.Sprintf("%013d-%s", time.Now().UnixMilli(), strings.ToLower(rand.Text()[:8]))
}

// meta is the metadata of the document under a series.
func (n *dicomNewDescription) meta(series *storage.Doc) dicomMeta {
	m, from := dicomMeta{}, dicomMeta(series.Meta)
	m.set(metaKind, dicomKindDescription)
	m.set(metaParent, series.Key)
	for _, key := range []string{dicomMetaSubjectID, dicomMetaStudyUID, dicomMetaStudyDate} {
		m.set(key, from.text(key))
	}
	m.set(dicomMetaDescribeModel, n.model)
	indexes := make([]string, len(n.indexes))
	for i, index := range n.indexes {
		indexes[i] = strconv.Itoa(index)
	}
	m.set(dicomMetaSliceIndexes, indexes...)
	m.setNumber(dicomMetaWindowCenter, &n.window.Center)
	m.setNumber(dicomMetaWindowWidth, &n.window.Width)
	m.set(dicomMetaTextLanguage, n.language)
	m.set(dicomMetaOrientation, n.orientation)
	m.set(dicomMetaSeriesDigest, n.digest)
	m.set(dicomMetaReviewStatus, dicomReviewCandidate)
	m.set(dicomMetaDisclaimer, dicomDescribeDisclaimer)
	return m
}

// storeDicomDescription stores a description under its series, which may have
// been deleted while the model was writing.
func (s *Server) storeDicomDescription(ctx context.Context, req *dicomDescribeRequest, n *dicomNewDescription) (*dicomDescribeResponse, error) {
	series, err := s.loadDicomSeriesDoc(ctx, req.Collection, req.Key)
	if err != nil {
		return nil, err
	}
	key := series.Key + "/descriptions/" + newDescriptionID()
	doc, _, err := s.dicomChildWriter(req.Collection, series).putDocument(key, n.meta(series), n.text, true, writeCondition{IfAbsent: true})
	if err == nil {
		err = s.dropDicomOrphan(req.Collection, series.Key, key)
	}
	if err != nil {
		return nil, dicomMaskStoreError(err)
	}
	return &dicomDescribeResponse{Description: dicomDescriptionAnswer{
		dicomDescriptionInfo: newDicomDescriptionInfo(&doc), SeriesKey: series.Key, Warning: n.warning,
	}}, nil
}

// newDicomDescriptionInfo reads a description document. A number that cannot be
// read is left out or 0.
func newDicomDescriptionInfo(doc *storage.Doc) dicomDescriptionInfo {
	m := dicomMeta(doc.Meta)
	info := dicomDescriptionInfo{
		Key: doc.Key, Text: doc.ContentMD, Model: m.text(dicomMetaDescribeModel), SliceIndexes: []int{}, CreatedAt: doc.AddedAt,
		Language: m.text(dicomMetaTextLanguage), ReviewStatus: cmp.Or(m.text(dicomMetaReviewStatus), dicomReviewCandidate),
		Disclaimer: dicomDescribeDisclaimer, Orientation: cmp.Or(m.text(dicomMetaOrientation), dicomOrientationUnknown),
	}
	for _, text := range m[dicomMetaSliceIndexes] {
		if index, err := strconv.Atoi(text); err == nil {
			info.SliceIndexes = append(info.SliceIndexes, index)
		}
	}
	if center, width := m.number(dicomMetaWindowCenter), m.number(dicomMetaWindowWidth); center != nil && width != nil {
		info.Window = dicomWindowAnswer{*center, *width}
	}
	return info
}

// timelineDescriptions lists the descriptions of a series, oldest first; pixels
// is nil when they cannot be read.
func timelineDescriptions(docs []storage.Doc, pixels *volume.Manifest) []dicomDescriptionInfo {
	out := make([]dicomDescriptionInfo, len(docs))
	for i := range docs {
		out[i] = newDicomDescriptionInfo(&docs[i])
		out[i].Stale = pixels == nil || dicomSeriesDigest(pixels) != first(docs[i].Meta[dicomMetaSeriesDigest])
	}
	return out
}

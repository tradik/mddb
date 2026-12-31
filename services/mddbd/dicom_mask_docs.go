package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"mddb/internal/segment"
	"mddb/internal/storage"
	"mddb/internal/volume"
)

// The document of a mask: what it says, and how it is written and read.

// Values of meta.method.
const (
	dicomMaskGrown    = "regionGrow"
	dicomMaskImported = "imported"
	dicomMaskOfFocus  = "denseFocus"
)

// dicomNewMask is a mask that is measured and not stored yet.
type dicomNewMask struct {
	label, slug, method string

	mask  *segment.Mask
	stats segment.Stats
	// digest names the slices the mask was made from (dicomSeriesDigest).
	digest string
	// bits names the stored bits (maskRef); set when they are written.
	bits string
	// gaps: slices are missing, so that the volume is a lower bound.
	gaps bool
	// report and seeds say how a mask was grown; empty for an imported one.
	report        *segment.Report
	openingRadius int
	seeds         []dicomSeed
	// located: the server found the organ itself; nil otherwise.
	located *dicomLocated
	// focus: the mask is a dense focus of another one; nil otherwise.
	focus *dicomMaskFocus
	// analysed: an analysis of the series made the mask; nil otherwise.
	analysed *dicomAnalysedPart
	// modelled: a model outside the server made the mask; nil otherwise.
	modelled *dicomModelled
	// currentSince is kept from the mask this one replaces (dicom_mask_current.go).
	currentSince string
	// sizeMm is the extent along the columns, rows and slices; nil when the
	// size of a voxel is not known.
	sizeMm []float64
	errors dicomMaskErrors
}

// dicomMaskKey is the key of a mask document.
func dicomMaskKey(seriesKey, slug string) string { return seriesKey + "/masks/" + slug }

// dicomSeriesDigest names the slices of a series and their values, in order.
// A mask is of use only for the slices it was made from.
func dicomSeriesDigest(m *volume.Manifest) string {
	h := sha256.New()
	for i := range m.Slices {
		_, _ = fmt.Fprintf(h, "%s %s\n", m.Slices[i].SopHash, m.Slices[i].Digest)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// meta is the metadata of the mask document of a series.
func (n *dicomNewMask) meta(series *storage.Doc, state string) dicomMeta {
	m, from := dicomMeta{}, dicomMeta(series.Meta)
	m.set(metaKind, dicomKindMask)
	m.set(metaParent, series.Key)
	for _, key := range []string{dicomMetaSubjectID, dicomMetaStudyUID, dicomMetaStudyDate} {
		m.set(key, from.text(key))
	}
	m.set(dicomMetaLabel, n.label)
	m.set(dicomMetaMethod, n.method)
	m.set(dicomMetaVoxelCount, strconv.FormatInt(n.stats.Voxels, 10))
	m.setNumber(dicomMetaVolumeMm3, n.stats.VolumeMm3)
	m.setNumber(dicomMetaMeanHu, &n.stats.Mean)
	m.set(dicomMetaSeriesDigest, n.digest)
	m.set(dicomMetaMaskBits, n.bits)
	m.set(dicomMetaReviewStatus, dicomReviewCandidate)
	m.set(dicomMetaImportState, state)
	m.setNumbers(dicomMetaSizeMm, n.sizeMm)
	n.errors.meta(m)
	if n.focus != nil {
		n.focus.meta(m)
	}
	if n.analysed != nil {
		n.analysed.meta(m)
	}
	if n.modelled != nil {
		n.modelled.meta(m)
	}
	m.set(dicomMetaCurrentSince, n.currentSince)
	if n.report == nil {
		return m
	}
	m.set(dicomMetaHuMin, strconv.Itoa(n.report.Min))
	m.set(dicomMetaHuMax, strconv.Itoa(n.report.Max))
	m.set(dicomMetaOpeningRadius, strconv.Itoa(n.openingRadius))
	seeds := make([]string, len(n.seeds))
	for i, seed := range n.seeds {
		seeds[i] = fmt.Sprintf("%d,%d,%d", seed.Slice, seed.Row, seed.Column)
	}
	m.set(dicomMetaSeeds, seeds...)
	if n.located != nil {
		n.located.meta(m)
	}
	return m
}

// text is the content of the mask document.
func (n *dicomNewMask) text(m dicomMeta) string {
	t := &dicomText{}
	t.b.WriteString("# Mask: " + n.label + "\n\n")
	t.line("Study date", m.text(dicomMetaStudyDate))
	made := "imported"
	if n.report != nil {
		made = fmt.Sprintf("grown from %d seeds over %d to %d HU, opening radius %d", len(n.seeds), n.report.Min, n.report.Max, n.openingRadius)
	}
	if n.focus != nil {
		made = "dense focus of the mask " + n.focus.ParentMask
	}
	if n.analysed != nil {
		made = "outlined by the server in an analysis of the series, " + n.method
	}
	if n.located != nil {
		made = "found by the server, " + made
	}
	if n.modelled != nil {
		made = fmt.Sprintf("outlined by the model %s, version %s", n.modelled.Model.ID, n.modelled.Model.Version)
	}
	t.line("Method", made)
	t.line("Voxels", m.text(dicomMetaVoxelCount))
	if v := n.stats.VolumeMm3; v != nil {
		t.line("Volume", strconv.FormatFloat(*v, 'f', 1, 64)+" mm³")
	}
	t.line("Mean value", strconv.FormatFloat(n.stats.Mean, 'f', 1, 64)+" HU")
	t.line("Review status", dicomReviewCandidate)
	return strings.TrimSpace(t.b.String())
}

// dicomMaskInfo is what the document of a stored mask says.
type dicomMaskInfo struct {
	Key, SeriesKey, StudyDate string
	Label, Method             string
	VoxelCount                int64
	// VolumeMm3 is nil when the size of a voxel is not known.
	VolumeMm3    *float64
	MeanHu       float64
	ReviewStatus string
	// Grown says how a mask with Method regionGrow was made; nil for others.
	Grown *dicomMaskGrowth
	// Organ, Confidence and Incomplete are those of an organ the server found, or
	// a model outlined; empty for other masks.
	Organ      string
	Confidence *float64
	Incomplete bool
	// Made says which model made the mask; nil for others.
	Made *dicomMadeByModel
	// CurrentSince is when a clinician chose this outline, empty for never.
	CurrentSince string
	// Focus is set for a dense focus.
	Focus *dicomMaskFocus
	// SizeMm is nil for a mask stored before 2.19.16.
	SizeMm []float64
	// Errors are empty for a mask stored before 2.19.16.
	Errors dicomMaskErrors

	docID, digest, subject string
	// bits names the stored bits, see maskRef.
	bits string
	// stale: the series changed after the mask was made. Known only where outlines
	// are chosen between (finishedMasks).
	stale bool
}

// dicomMaskGrowth are the parameters of a grown mask. Sizes of two masks can
// be compared when they are the same, seeds apart.
type dicomMaskGrowth struct{ HuMin, HuMax, OpeningRadius int }

// newDicomMaskInfo reads a mask document. What cannot be read counts as 0,
// which no stored mask has as its size.
func newDicomMaskInfo(doc *storage.Doc) dicomMaskInfo {
	m := dicomMeta(doc.Meta)
	voxels, _ := strconv.ParseInt(m.text(dicomMetaVoxelCount), 10, 64)
	info := dicomMaskInfo{
		Key: doc.Key, SeriesKey: m.text(metaParent), StudyDate: m.text(dicomMetaStudyDate),
		Label: m.text(dicomMetaLabel), Method: m.text(dicomMetaMethod), VoxelCount: voxels,
		VolumeMm3: m.number(dicomMetaVolumeMm3), ReviewStatus: cmp.Or(m.text(dicomMetaReviewStatus), dicomReviewCandidate),
		docID: doc.ID, subject: m.text(dicomMetaSubjectID), digest: m.text(dicomMetaSeriesDigest), bits: m.text(dicomMetaMaskBits),
	}
	info.SizeMm, info.Errors = m.numbers(dicomMetaSizeMm, 3), newDicomMaskErrors(m)
	if info.Method == dicomMaskOfFocus {
		info.Focus = newDicomMaskFocus(m)
	}
	if mean := m.number(dicomMetaMeanHu); mean != nil {
		info.MeanHu = *mean
	}
	low, high := m.number(dicomMetaHuMin), m.number(dicomMetaHuMax)
	if m.text(dicomMetaLocated) == dicomLocatedAutomatically {
		info.Organ, info.Confidence, info.Incomplete = m.text(dicomMetaOrgan), m.number(dicomMetaConfidence), m.flag(dicomMetaIncomplete)
	}
	if info.Method == dicomMaskGrown && low != nil && high != nil {
		info.Grown = &dicomMaskGrowth{int(*low), int(*high), derefInt(m.count(dicomMetaOpeningRadius), 0)}
	}
	info.readModel(m)
	return info
}

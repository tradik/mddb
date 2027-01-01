package main

import (
	"cmp"
	"strconv"

	"mddb/internal/novelty"
	"mddb/internal/segment"
	"mddb/internal/segmenter"
)

// Masks a segmentation model made (dicom_segmenter.go): where one came from, and
// what the document says about it.

// dicomMaskOfSegmenter is the meta.method of these masks.
const dicomMaskOfSegmenter = "segmenter"

// Where an outline comes from. The first two are also what a request can prefer.
const (
	dicomSourceBuiltin   = "builtin"   // the server found it, or an analysis of the server
	dicomSourceSegmenter = "segmenter" // the model of the operator
	dicomSourceSeeds     = "seeds"     // grown from voxels a caller gave
	dicomSourceImported  = "imported"
)

// dicomModelStructure starts the name of a structure that is none of package
// locate, so that it cannot be taken for one.
const dicomModelStructure = "model:"

const dicomCaveatSegmenter = "A segmentation model outside the server outlined the structure. The server checked only that the outline " +
	"fits the series: it can be wrong, and the model may not have been made for a scan like this."

// dicomMadeByModel is where a mask of a model came from.
type dicomMadeByModel struct {
	Model    segmenter.Model
	Contract int
	// At is when the result arrived, RFC 3339.
	At string
	// Structure is the organ, or dicomModelStructure and the name the model gave.
	Structure string
}

// dicomModelled is what a new mask of a model has besides its voxels.
type dicomModelled struct {
	dicomMadeByModel

	// organ is one of package locate, empty for any other structure.
	organ      string
	confidence *float64
	// incomplete: the structure reaches the end of the scan.
	incomplete bool
	// vectors have the length dimension; nil for a model without.
	vectors   *novelty.Set
	dimension int
}

// meta adds what the mask document says about its origin.
func (p *dicomModelled) meta(m dicomMeta) {
	m.set(dicomMetaModelID, p.Model.ID)
	m.set(dicomMetaModelVersion, p.Model.Version)
	m.set(dicomMetaModelContract, strconv.Itoa(p.Contract))
	m.set(dicomMetaModelMadeAt, p.At)
	m.set(dicomMetaStructure, p.Structure)
	m.set(dicomMetaOrgan, p.organ)
	m.setNumber(dicomMetaConfidence, p.confidence)
	if p.incomplete {
		m.set(dicomMetaIncomplete, strconv.FormatBool(true))
	}
}

// answer adds the same to an answer about the mask.
func (p *dicomModelled) answer(a *dicomMaskAnswer) {
	a.Model, a.Structure, a.Organ, a.Confidence, a.Incomplete = &p.Model, p.Structure, p.organ, p.confidence, p.incomplete
	if p.incomplete {
		a.Caveats = append(a.Caveats, dicomCaveatIncomplete)
	}
}

// readModel fills in what a document says about the model that made the mask.
func (i *dicomMaskInfo) readModel(m dicomMeta) {
	i.CurrentSince = m.text(dicomMetaCurrentSince)
	if i.Method != dicomMaskOfSegmenter {
		return
	}
	i.Made = &dicomMadeByModel{
		Model:    segmenter.Model{ID: m.text(dicomMetaModelID), Version: m.text(dicomMetaModelVersion)},
		Contract: derefInt(m.count(dicomMetaModelContract), 0), At: m.text(dicomMetaModelMadeAt), Structure: m.text(dicomMetaStructure),
	}
	i.Organ, i.Confidence, i.Incomplete = m.text(dicomMetaOrgan), m.number(dicomMetaConfidence), m.flag(dicomMetaIncomplete)
}

// model names the model that made the mask, nil for none.
func (i *dicomMaskInfo) model() *segmenter.Model {
	if i.Made == nil {
		return nil
	}
	return &i.Made.Model
}

// located is the value of located in answers: how the server itself found an
// organ.
func (i *dicomMaskInfo) located() string {
	if i.Organ == "" || i.Made != nil {
		return ""
	}
	return dicomLocatedAutomatically
}

// source is where the outline comes from.
func (i *dicomMaskInfo) source() string { return dicomMaskSource(i.Method, i.Organ != "") }

func dicomMaskSource(method string, found bool) string {
	switch {
	case method == dicomMaskOfSegmenter:
		return dicomSourceSegmenter
	case method == dicomMaskImported:
		return dicomSourceImported
	case method == dicomMaskGrown && !found:
		return dicomSourceSeeds
	}
	return dicomSourceBuiltin
}

// decided reports whether a person judged the mask or chose it.
func (i *dicomMaskInfo) decided() bool {
	return i.CurrentSince != "" || cmp.Or(i.ReviewStatus, dicomReviewCandidate) != dicomReviewCandidate
}

// touchesEnd reports whether a mask has voxels in the first or the last slice.
func touchesEnd(mask *segment.Mask) bool {
	b, hasVoxels := mask.Bounds()
	return hasVoxels && (b.Slices.Start == 0 || b.Slices.End == mask.Dims().Slices)
}

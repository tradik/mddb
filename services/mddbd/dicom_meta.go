package main

import (
	"slices"
	"strconv"
	"strings"
)

// Metadata keys of the dicom module's documents. A study document has the
// study keys; a series document has them too, plus the series keys and
// meta.parent holding the study document's key. Values are strings, as all
// metadata: numbers in decimal form, pairs joined with a backslash as DICOM
// writes them.
const (
	// Study keys.
	dicomMetaSubjectID = "subjectId"
	dicomMetaStudyUID  = "studyInstanceUid"
	dicomMetaStudyDate = "studyDate" // YYYY-MM-DD
	dicomMetaModality  = "modality"
	dicomMetaBodyPart  = "bodyPart"

	// dicomMetaDescription is the free-text description of a study or of a
	// series; stored only with MDDB_DICOM_KEEP_DESCRIPTIONS.
	dicomMetaDescription = "description"

	// Identifying study keys; stored only with MDDB_DICOM_KEEP_IDENTIFIERS.
	dicomMetaPatientName      = "patientName"
	dicomMetaPatientID        = "patientId"
	dicomMetaPatientBirthDate = "patientBirthDate" // YYYY-MM-DD

	// Series keys.
	dicomMetaSeriesUID      = "seriesInstanceUid"
	dicomMetaFrameOfRef     = "frameOfReferenceUid"
	dicomMetaSliceCount     = "sliceCount"
	dicomMetaSliceThickness = "sliceThickness" // mm
	dicomMetaPixelSpacing   = "pixelSpacing"   // row\column, mm
	dicomMetaKernel         = "kernel"
	dicomMetaKvp            = "kvp"
	dicomMetaContrast       = "contrast"       // yes, no or unknown
	dicomMetaOrientation    = "orientation"    // six direction cosines; of a description: standard or unknown
	dicomMetaCoverageMm     = "coverageMm"     // extent along the slice normal
	dicomMetaGeometryIssues = "geometryIssues" // volume issue codes, one value each
	dicomMetaBurnedIn       = "burnedIn"       // yes, no or unknown
	dicomMetaRecognizable   = "recognizable"   // yes, no or unknown: whether a person could be recognized
	dicomMetaHasPixels      = "hasPixels"      // true or false
	dicomMetaCalibrated     = "calibrated"     // true when stored values rescale to HU
	dicomMetaImportState    = "importState"

	// Finding keys (a finding is written with the ordinary add).
	dicomMetaSliceIndex   = "sliceIndex"
	dicomMetaSource       = "source"
	dicomMetaReviewStatus = "reviewStatus"

	// Mask keys; a mask has subjectId, studyInstanceUid, studyDate, parent,
	// importState and reviewStatus too.
	dicomMetaLabel        = "label"
	dicomMetaMethod       = "method" // regionGrow or imported
	dicomMetaVoxelCount   = "voxelCount"
	dicomMetaVolumeMm3    = "volumeMm3"
	dicomMetaMeanHu       = "meanHu"
	dicomMetaSeriesDigest = "seriesDigest" // the slices the mask was made from
	dicomMetaMaskBits     = "maskBits"     // which stored bits are the mask's
	// How a grown mask was made.
	dicomMetaHuMin         = "huMin"
	dicomMetaHuMax         = "huMax"
	dicomMetaOpeningRadius = "openingRadius"
	dicomMetaSeeds         = "seeds" // slice,row,column, one value each

	// Description keys; a description has subjectId, studyInstanceUid,
	// studyDate, parent, seriesDigest and reviewStatus too.
	dicomMetaDescribeModel = "describeModel"
	dicomMetaSliceIndexes  = "sliceIndexes" // the images the model got, one value each
	dicomMetaWindowCenter  = "windowCenter"
	dicomMetaWindowWidth   = "windowWidth"
	dicomMetaTextLanguage  = "textLanguage" // BCP 47
	dicomMetaDisclaimer    = "disclaimer"
)

// dicomOwnedMeta are the metadata keys the module owns in the documents it
// writes: studies, series, masks and descriptions. They describe the stored pixels and whose
// they are, and the checks on privacy, subject and comparison rest on them, so
// an ordinary write cannot change them (dicom_owned.go) and the caller of an
// import cannot set them. Every other key stays editable: bodyPart, description,
// label and reviewStatus, which a person may correct, sliceIndex and source,
// which belong to findings, and the caller's own.
var dicomOwnedMeta = []string{
	metaKind, metaParent, dicomMetaSubjectID, dicomMetaStudyUID, dicomMetaSeriesUID, dicomMetaStudyDate, dicomMetaModality,
	dicomMetaPatientName, dicomMetaPatientID, dicomMetaPatientBirthDate,
	dicomMetaFrameOfRef, dicomMetaSliceCount, dicomMetaSliceThickness, dicomMetaPixelSpacing,
	dicomMetaKernel, dicomMetaKvp, dicomMetaContrast, dicomMetaOrientation, dicomMetaCoverageMm, dicomMetaGeometryIssues,
	dicomMetaBurnedIn, dicomMetaRecognizable, dicomMetaHasPixels, dicomMetaCalibrated, dicomMetaImportState,
	dicomMetaMethod, dicomMetaVoxelCount, dicomMetaVolumeMm3, dicomMetaMeanHu, dicomMetaSeriesDigest, dicomMetaMaskBits,
	dicomMetaHuMin, dicomMetaHuMax, dicomMetaOpeningRadius, dicomMetaSeeds,
	dicomMetaDescribeModel, dicomMetaSliceIndexes, dicomMetaWindowCenter, dicomMetaWindowWidth, dicomMetaTextLanguage, dicomMetaDisclaimer,
}

// Values of meta.importState: pixels are readable only when complete.
const (
	dicomImportPartial  = "partial"
	dicomImportComplete = "complete"
)

// dicomTextUnknown stands for a yes or no that the source does not state.
const dicomTextUnknown = "unknown"

// dicomMeta is the metadata of a document of the module, which is text: an
// import collects it with the set functions, the others turn it into the
// values the answers hold. A value that is missing or cannot be read counts as
// not recorded.
type dicomMeta map[string][]string

// set stores the values of a key; one the source does not give is left out.
func (m dicomMeta) set(key string, values ...string) {
	if values = slices.DeleteFunc(values, func(v string) bool { return v == "" }); len(values) > 0 {
		m[key] = values
	}
}

// setNumber stores a number in decimal form, nothing for nil.
func (m dicomMeta) setNumber(key string, v *float64) {
	if v != nil {
		m.set(key, dicomNumber(*v))
	}
}

// text is the first value, "" for none.
func (m dicomMeta) text(key string) string { return first(m[key]) }

// joined is every value, joined as DICOM writes them: a kernel can have two.
func (m dicomMeta) joined(key string) string { return strings.Join(m[key], `\`) }

func (m dicomMeta) flag(key string) bool { return m.text(key) == "true" }

// yesNo is yes, no or unknown.
func (m dicomMeta) yesNo(key string) string {
	if v := m.text(key); v == "yes" || v == "no" {
		return v
	}
	return dicomTextUnknown
}

// number returns nil for a value that is not recorded.
func (m dicomMeta) number(key string) *float64 {
	if values := m.numbers(key, 1); values != nil {
		return &values[0]
	}
	return nil
}

// numbers reads count numbers joined with a backslash, nil when there are
// more, fewer or none.
func (m dicomMeta) numbers(key string, count int) []float64 {
	parts := strings.Split(m.text(key), `\`)
	if len(parts) != count {
		return nil
	}
	values := make([]float64, count)
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || !dicomFinite(v) {
			return nil
		}
		values[i] = v
	}
	return values
}

// count reads a whole number from 0, nil when there is none.
func (m dicomMeta) count(key string) *int {
	n, err := strconv.Atoi(m.text(key))
	if err != nil || n < 0 {
		return nil
	}
	return &n
}

// list returns every value, never nil.
func (m dicomMeta) list(key string) []string {
	return append([]string{}, m[key]...)
}

// imported reports whether the import of the series is finished.
func (m dicomMeta) imported() bool { return m.text(dicomMetaImportState) == dicomImportComplete }

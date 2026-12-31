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

	// Stored only with MDDB_DICOM_KEEP_DEMOGRAPHICS (dicom_demographics.go).
	dicomMetaPatientSex     = "patientSex"     // F, M or O
	dicomMetaPatientAgeBand = "patientAgeBand" // as 40-44
	dicomMetaPatientWeight  = "patientWeightKg"
	dicomMetaPatientHeight  = "patientHeightM"

	// Series keys.
	dicomMetaSeriesUID      = "seriesInstanceUid"
	dicomMetaFrameOfRef     = "frameOfReferenceUid"
	dicomMetaSliceCount     = "sliceCount"
	dicomMetaSliceThickness = "sliceThickness" // mm
	dicomMetaPixelSpacing   = "pixelSpacing"   // row\column, mm
	dicomMetaKernel         = "kernel"
	dicomMetaKvp            = "kvp"
	dicomMetaContrast       = "contrast"        // yes, no or unknown
	dicomMetaOrientation    = "orientation"     // six direction cosines; of a description: standard or unknown
	dicomMetaPosition       = "patientPosition" // HFS and the like: how the patient lay in the scanner
	dicomMetaCoverageMm     = "coverageMm"      // extent along the slice normal
	dicomMetaGeometryIssues = "geometryIssues"  // volume issue codes, one value each
	dicomMetaBurnedIn       = "burnedIn"        // yes, no or unknown
	dicomMetaRecognizable   = "recognizable"    // yes, no or unknown: whether a person could be recognized
	dicomMetaHasPixels      = "hasPixels"       // true or false
	dicomMetaCalibrated     = "calibrated"      // true when stored values rescale to HU
	dicomMetaImportState    = "importState"

	// Finding keys (a finding is written with the ordinary add).
	dicomMetaSliceIndex   = "sliceIndex"
	dicomMetaSource       = "source"
	dicomMetaReviewStatus = "reviewStatus"

	// Mask keys; a mask has subjectId, studyInstanceUid, studyDate, parent,
	// importState and reviewStatus too.
	dicomMetaLabel        = "label"
	dicomMetaMethod       = "method" // regionGrow, denseFocus, imported or one of dicom_analysis_masks.go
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
	// How the server found an organ (dicom_locate.go).
	dicomMetaLocated    = "located" // automatic
	dicomMetaOrgan      = "organ"
	dicomMetaConfidence = "confidence" // 0 to 1
	dicomMetaIncomplete = "incomplete" // true when the scan ends inside the organ
	// A dense focus of an organ (dicom_focus.go); confidence is that of the
	// suggestion.
	dicomMetaParentMask    = "parentMask"
	dicomMetaCentreMm      = "centreMm" // x\y\z in the axes of the patient
	dicomMetaMaxDiameterMm = "maxDiameterMm"
	dicomMetaMaxHu         = "maxHu"
	dicomMetaCoreHu        = "coreHu"
	dicomMetaFocusRegion   = "focusRegion"
	dicomMetaFocusThird    = "focusThird"
	dicomMetaSuggestion    = "suggestion"
	// Extent along the columns, rows and slices, a\b\c, of every mask.
	dicomMetaSizeMm = "sizeMm"
	// The measurement errors of a mask (dicom_errors.go), one value for every
	// source, as "voxelSize 12.5".
	dicomMetaVolumeError      = "volumeError"
	dicomMetaMeanHuError      = "meanHuError"
	dicomMetaMaxDiameterError = "maxDiameterError"
	// What a mask of an analysis shows (dicom_analysis_masks.go).
	dicomMetaAnalysisPart  = "analysisPart"  // vertebra, vessel, calcium or a class of tissue
	dicomMetaAnalysisLevel = "analysisLevel" // the name of a vertebra
	// Which model made a mask, when, and what it shows (dicom_mask_model.go).
	dicomMetaModelID       = "segmenterModel"
	dicomMetaModelVersion  = "segmenterVersion"
	dicomMetaModelContract = "segmenterContract"
	dicomMetaModelMadeAt   = "segmentedAt"
	dicomMetaStructure     = "structure"
	// Since when a mask is the one a clinician chose (dicom_mask_current.go).
	dicomMetaCurrentSince = "currentSince"

	// Description keys; a description has subjectId, studyInstanceUid,
	// studyDate, parent, seriesDigest and reviewStatus too.
	dicomMetaDescribeModel = "describeModel"
	dicomMetaSliceIndexes  = "sliceIndexes" // the images the model got, one value each
	dicomMetaWindowCenter  = "windowCenter"
	dicomMetaWindowWidth   = "windowWidth"
	dicomMetaTextLanguage  = "textLanguage" // BCP 47
	dicomMetaDisclaimer    = "disclaimer"

	// Explanation keys (dicom_explain_docs.go); an explanation has subjectId,
	// studyInstanceUid, studyDate, parent, describeModel, textLanguage and
	// disclaimer too.
	dicomMetaExplanationStatus = "explanationStatus" // draft or approved
	dicomMetaExplanationDigest = "explanationDigest" // SHA-256 of the content
	dicomMetaReadingLevel      = "readingLevel"
	dicomMetaApprovedBy        = "approvedBy" // user name
	dicomMetaApprovedAt        = "approvedAt" // Unix seconds

	// dicomMetaClinicalRecord is what a clinician entered, as JSON
	// (dicom_clinical_record.go).
	dicomMetaClinicalRecord = "clinicalRecord"

	// Keys of a stored analysis (dicom_analysis_saved.go); it has subjectId,
	// studyInstanceUid, studyDate, parent, seriesDigest and maskBits too.
	dicomMetaAnalysis         = "analysis" // spine, aorta or body
	dicomMetaAnalysisOptions  = "analysisOptions"
	dicomMetaAnalysisVersion  = "analysisVersion"
	dicomMetaAnalysisSoftware = "analysisSoftware"
)

// dicomOwnedMeta are the metadata keys the module owns in the documents it
// writes: studies, series, masks, descriptions, explanations, events and
// calculations. They describe the stored pixels and whose
// they are, and the checks on privacy, subject and comparison rest on them, so
// an ordinary write cannot change them (dicom_owned.go) and the caller of an
// import cannot set them. Every other key stays editable: bodyPart, description,
// label and reviewStatus, which a person may correct, sliceIndex and source,
// which belong to findings, and the caller's own.
var dicomOwnedMeta = []string{
	metaKind, metaParent, dicomMetaSubjectID, dicomMetaStudyUID, dicomMetaSeriesUID, dicomMetaStudyDate, dicomMetaModality,
	dicomMetaPatientName, dicomMetaPatientID, dicomMetaPatientBirthDate, dicomMetaPatientSex, dicomMetaPatientAgeBand,
	dicomMetaPatientWeight, dicomMetaPatientHeight, dicomMetaFrameOfRef, dicomMetaSliceCount, dicomMetaSliceThickness, dicomMetaPixelSpacing,
	dicomMetaKernel, dicomMetaKvp, dicomMetaContrast, dicomMetaOrientation, dicomMetaPosition, dicomMetaCoverageMm, dicomMetaGeometryIssues,
	dicomMetaBurnedIn, dicomMetaRecognizable, dicomMetaHasPixels, dicomMetaCalibrated, dicomMetaImportState,
	dicomMetaMethod, dicomMetaVoxelCount, dicomMetaVolumeMm3, dicomMetaMeanHu, dicomMetaSeriesDigest, dicomMetaMaskBits,
	dicomMetaHuMin, dicomMetaHuMax, dicomMetaOpeningRadius, dicomMetaSeeds,
	dicomMetaLocated, dicomMetaOrgan, dicomMetaConfidence, dicomMetaIncomplete,
	dicomMetaParentMask, dicomMetaCentreMm, dicomMetaMaxDiameterMm, dicomMetaMaxHu, dicomMetaCoreHu, dicomMetaFocusRegion,
	dicomMetaFocusThird, dicomMetaSuggestion, dicomMetaSizeMm,
	dicomMetaVolumeError, dicomMetaMeanHuError, dicomMetaMaxDiameterError, dicomMetaAnalysisPart, dicomMetaAnalysisLevel,
	dicomMetaModelID, dicomMetaModelVersion, dicomMetaModelContract, dicomMetaModelMadeAt, dicomMetaStructure, dicomMetaCurrentSince,
	dicomMetaDescribeModel, dicomMetaSliceIndexes, dicomMetaWindowCenter, dicomMetaWindowWidth, dicomMetaTextLanguage, dicomMetaDisclaimer,
	dicomMetaExplanationStatus, dicomMetaExplanationDigest, dicomMetaReadingLevel, dicomMetaApprovedBy, dicomMetaApprovedAt,
	dicomMetaClinicalRecord,
	dicomMetaAnalysis, dicomMetaAnalysisOptions, dicomMetaAnalysisVersion, dicomMetaAnalysisSoftware,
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

// setNumbers stores numbers as numbers reads them.
func (m dicomMeta) setNumbers(key string, values []float64) {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = dicomNumber(v)
	}
	m.set(key, strings.Join(parts, `\`))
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

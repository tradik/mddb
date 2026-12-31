package main

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"mddb/internal/dicom"
	"mddb/internal/storage"
	"mddb/internal/volume"
)

// The study and series documents an import writes: metadata from the technical
// attributes, and an English text made from that metadata.

// dicomPositionCode matches the codes of a patient who lies on the table.
var dicomPositionCode = regexp.MustCompile(`^[HF]F(S|P|DL|DR)$`)

func dicomStudyKey(studyUID string) string { return "dicom/" + studyUID }

func dicomSeriesKey(studyUID, seriesUID string) string {
	return dicomStudyKey(studyUID) + "/" + seriesUID
}

// dicomSeriesFacts is what an import found out about a series as a whole,
// earlier uploads included.
type dicomSeriesFacts struct {
	sliceCount int
	coverage   float64 // mm, 0 when unknown
	issues     []string
	burnedIn   string
	// recognizable: a person could be recognized from the images.
	recognizable string
	calibrated   bool
	hasPixels    bool
	state        string
	// isNew: the series had no document before.
	isNew bool
}

// measured replaces what the files let expect by what is stored, the slices of
// other imports included; nil stands for no stored pixels.
func (f *dicomSeriesFacts) measured(m *volume.Manifest) {
	if f.hasPixels = m != nil; !f.hasPixels {
		return
	}
	f.sliceCount, f.issues, f.coverage = len(m.Slices), m.GeometryIssues, 0
	f.burnedIn, f.recognizable, f.calibrated = slicesBurnedIn(m.Slices), volumeRecognizable(m), calibratedVolume(m)
	if m.Geometry != nil && m.SliceSpacing > 0 {
		f.coverage = m.Slices[len(m.Slices)-1].Position - m.Slices[0].Position + m.SliceSpacing
	}
}

// dicomGeometryIssues names the reader's findings with the codes of a stored
// volume.
func dicomGeometryIssues(g dicom.Geometry) []string {
	var issues []string
	if len(g.Duplicates) > 0 {
		issues = append(issues, volume.IssueDuplicatePosition)
	}
	if g.IrregularSpacing {
		issues = append(issues, volume.IssueIrregularSpacing)
	}
	if len(g.Gaps) > 0 {
		issues = append(issues, volume.IssueSliceGap)
	}
	return issues
}

// burnedInOf is the state the files of a series declare together.
func burnedInOf(images []*dicomImage) string {
	state := images[0].header.Tech.BurnedInAnnotation.String()
	for _, image := range images[1:] {
		state = combineBurnedIn(state, image.header.Tech.BurnedInAnnotation.String())
	}
	return state
}

// newMeta is the metadata every document of a study has.
func (im *dicomImport) newMeta(kind string, study *dicomImportStudy) dicomMeta {
	m := dicomMeta{}
	for key, values := range im.req.meta {
		m[key] = values
	}
	m.set(metaKind, kind)
	m.set(dicomMetaSubjectID, study.subject)
	m.set(dicomMetaStudyUID, study.uid)
	m.set(dicomMetaStudyDate, study.date)
	return m
}

func (im *dicomImport) seriesMeta(si *dicomSeriesImport) dicomMeta {
	m, t, f := im.newMeta(dicomKindSeries, si.study), &si.plan.images[0].header.Tech, si.facts
	m.set(metaParent, dicomStudyKey(si.study.uid))
	m.set(dicomMetaSeriesUID, si.series.uid)
	m.set(dicomMetaModality, si.series.modality)
	m.set(dicomMetaBodyPart, cmp.Or(im.req.bodyPart, si.series.bodyPart))
	if im.s.Dicom.KeepDescriptions {
		m.set(dicomMetaDescription, si.series.description)
	}
	m.set(dicomMetaFrameOfRef, t.FrameOfReferenceUID)
	m.set(dicomMetaSliceCount, strconv.Itoa(f.sliceCount))
	if t.SliceThickness != nil && *t.SliceThickness > 0 {
		m.setNumber(dicomMetaSliceThickness, t.SliceThickness)
	}
	// A spacing at the detector is not a size in the patient: it is left out.
	if spacing, basis := t.MeasurementSpacing(); basis == dicom.SpacingPatient {
		m.set(dicomMetaPixelSpacing, dicomNumbers(spacing[:]))
	}
	m.set(dicomMetaKernel, t.ConvolutionKernel...)
	m.setNumber(dicomMetaKvp, t.KVP)
	m.set(dicomMetaContrast, t.ContrastUsed.String())
	if position := strings.TrimSpace(t.PatientPosition); dicomPositionCode.MatchString(position) {
		m.set(dicomMetaPosition, position)
	}
	if o := t.ImageOrientationPatient; o != nil {
		m.set(dicomMetaOrientation, dicomNumbers(o[:]))
	}
	if f.coverage > 0 {
		// To a micrometre: the sum of rounded positions is no more exact.
		m.set(dicomMetaCoverageMm, strconv.FormatFloat(f.coverage, 'f', 3, 64))
	}
	m.set(dicomMetaGeometryIssues, slices.Clone(f.issues)...)
	m.set(dicomMetaBurnedIn, f.burnedIn)
	m.set(dicomMetaRecognizable, f.recognizable)
	m.set(dicomMetaHasPixels, strconv.FormatBool(f.hasPixels))
	m.set(dicomMetaCalibrated, strconv.FormatBool(f.calibrated))
	m.set(dicomMetaImportState, f.state)
	return m
}

// putStudy writes the study document. Its modalities and body parts are those
// of all series, the ones of earlier uploads first.
func (im *dicomImport) putStudy(study *dicomImportStudy) error {
	key := dicomStudyKey(study.uid)
	return im.putOwned(study, key, func() error {
		if err := im.checkSeriesSubjects(study); err != nil {
			return err
		}
		return im.writeStudyDocument(study, key)
	})
}

func (im *dicomImport) writeStudyDocument(study *dicomImportStudy, key string) error {
	var modalities, bodyParts []string
	// An error is a study that is new, or a database that fails the write too.
	if stored, err := im.s.loadDocByRef(im.req.collection, key, dicomDocumentLang); err == nil {
		modalities = append(modalities, stored.Meta[dicomMetaModality]...)
		bodyParts = append(bodyParts, stored.Meta[dicomMetaBodyPart]...)
	}
	for _, series := range study.series {
		modalities = appendNew(modalities, series.modality)
		bodyParts = appendNew(bodyParts, series.bodyPart)
	}
	if im.req.bodyPart != "" {
		bodyParts = []string{im.req.bodyPart}
	}
	m := im.newMeta(dicomKindStudy, study)
	m.set(dicomMetaModality, modalities...)
	m.set(dicomMetaBodyPart, bodyParts...)
	if im.s.Dicom.KeepDescriptions {
		m.set(dicomMetaDescription, study.description)
	}
	if im.s.Dicom.KeepIdentifiers {
		m.set(dicomMetaPatientName, clipDicomText(dicomPersonName(study.identity.PatientName), dicomMaxDescription))
		m.set(dicomMetaPatientID, clipDicomText(study.identity.PatientID, dicomMaxDescription))
		m.set(dicomMetaPatientBirthDate, study.identity.PatientBirthDate)
	}
	if im.s.Dicom.KeepDemographics {
		m.setDemographics(&study.identity, study.date)
	}
	_, _, err := im.putDocument(key, m, dicomStudyText(m), true, writeCondition{})
	return err
}

func appendNew(list []string, value string) []string {
	if value == "" || slices.Contains(list, value) {
		return list
	}
	return append(list, value)
}

// putDocument writes one document the way every upload does, and as the module:
// it is the one place that may write the keys the module owns. What the server
// is set not to keep goes from its history as well.
func (im *dicomImport) putDocument(key string, meta dicomMeta, text string, saveRevision bool, cond writeCondition) (storage.Doc, bool, error) {
	// Checked here first: the error of the write itself may quote a value.
	if im.s.SchemaManager.Validate(im.req.collection, meta) != nil {
		return storage.Doc{}, false, dicomInvalid("the metadata does not fit the schema of the collection")
	}
	doc, isNew, err := im.s.addDocumentIf(docWrite{
		collection: im.req.collection, key: key, lang: dicomDocumentLang, meta: meta, contentMD: text,
		ttl: im.req.ttl, saveRevision: saveRevision, cond: cond, dicomModule: true,
	})
	if err == nil {
		err = im.dropWithheldHistory(doc.ID, saveRevision)
	}
	return doc, isNew, err
}

package main

import (
	"cmp"
	"errors"
	"strings"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// What the first pass of an import found: the images of an upload, sorted into
// studies and series.

// dicomImage is one image file of an import.
type dicomImage struct {
	file dicomFile
	// header is what is kept of the file's header.
	header *dicom.Instance
	frames int
	// obstacle is why the pixels cannot be read, nil when they can.
	obstacle error
}

// dicomImportSeries is the part of a series one upload holds.
type dicomImportSeries struct {
	uid, modality, bodyPart, description string

	// showsFace: an image is of a body part in dicomFaceParts.
	showsFace bool

	images []*dicomImage
	// frames counts those of images; over dicomMaxSeriesFrames no image is
	// kept and the series is refused.
	frames int
	seen   map[string]bool // by SOP Instance UID
}

// dicomImportStudy is the part of a study one upload holds.
type dicomImportStudy struct {
	uid, subject, date, description string

	// status is how the import of the study ended, for the audit log: 200 when
	// a series was stored, else that of the first refusal. It is 0 when the
	// import ended before the study did.
	status int

	identity dicom.Identity
	series   []*dicomImportSeries
	byUID    map[string]*dicomImportSeries
}

// dicomInventory is what the first pass found.
type dicomInventory struct {
	studies []*dicomImportStudy
	byUID   map[string]*dicomImportStudy
	series  int
}

// add puts an image into its series. An error says why it is left out.
func (inv *dicomInventory) add(file dicomFile, in *dicom.Instance, subject string) error {
	t := &in.Tech
	if !isDicomUID(t.StudyInstanceUID) || !isDicomUID(t.SeriesInstanceUID) || !isDicomUID(t.SOPInstanceUID) {
		return dicomInvalid("a study, series or image UID is missing or malformed")
	}
	study := inv.byUID[t.StudyInstanceUID]
	if study != nil && study.subject != subject {
		return dicomInvalid("the image names another patient than the rest of its study")
	}
	if study == nil || study.byUID[t.SeriesInstanceUID] == nil {
		if inv.series++; inv.series > dicomMaxUploadSeries {
			return errDicomTooManySeries
		}
	}
	if study == nil {
		study = &dicomImportStudy{
			uid: strings.Clone(t.StudyInstanceUID), subject: subject, identity: in.Identity,
			description: clipDicomText(t.StudyDescription, dicomMaxDescription),
			byUID:       map[string]*dicomImportSeries{},
		}
		inv.byUID[study.uid] = study
		inv.studies = append(inv.studies, study)
	}
	if study.date == "" {
		study.date = strings.Clone(cmp.Or(t.StudyDate, t.SeriesDate, t.AcquisitionDate, t.ContentDate))
	}
	study.add(file, in)
	return nil
}

// add puts an image into its series; the same image again is left out.
func (study *dicomImportStudy) add(file dicomFile, in *dicom.Instance) {
	t := &in.Tech
	series := study.byUID[t.SeriesInstanceUID]
	if series == nil {
		series = &dicomImportSeries{
			uid: strings.Clone(t.SeriesInstanceUID), seen: map[string]bool{},
			modality:    cmp.Or(dicomCode(t.Modality), dicomModalityOther),
			bodyPart:    dicomCode(t.BodyPartExamined),
			description: clipDicomText(t.SeriesDescription, dicomMaxDescription),
		}
		study.byUID[series.uid] = series
		study.series = append(study.series, series)
	}
	series.showsFace = series.showsFace || isFacePart(dicomCode(t.BodyPartExamined))
	if series.frames > dicomMaxSeriesFrames || series.seen[t.SOPInstanceUID] {
		return
	}
	image := &dicomImage{file: file, header: sliceHeader(t), frames: 1}
	// The copy of the header: the original keeps its padding in memory.
	series.seen[image.header.Tech.SOPInstanceUID] = true
	if n := t.NumberOfFrames; n != nil {
		// One more than allowed is as good as any larger number.
		image.frames = min(max(1, *n), volume.MaxSlices+1)
	}
	if series.frames += image.frames; series.frames > dicomMaxSeriesFrames {
		series.images, series.seen = nil, nil
		return
	}
	if err := in.PixelError(); !errors.Is(err, dicom.ErrNoPixelData) {
		image.obstacle = err
	} else if slope, _ := dicomRescale(t); slope == 0 {
		image.obstacle = dicomInvalid("the rescale slope is 0")
	}
	series.images = append(series.images, image)
}

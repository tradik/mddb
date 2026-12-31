package main

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	"mddb/internal/dicom"
)

// DICOM as text (module dicom): one file becomes an English description of
// its header, never of its pixels. It serves the paths that make text of a
// file - /v1/extract/process, mail attachments, the source sync. A file sent
// to a collection is refused by convertFile: images are imported by upload.

// formatDicom is the format name of a DICOM file, its usual extension.
const formatDicom = "dcm"

const (
	// dicomHeadBytes is how much of a file isDicomFile looks at.
	dicomHeadBytes = 4 << 10
	// dicomTextMaxBytes bounds the header of a file read for its text, and
	// dicomHeaderMaxInflated that of a deflated one; the pixels are not read.
	dicomTextMaxBytes = 64 << 20
)

// errDicomNeedsUpload is why a write that carries the file in its request
// body does not take DICOM.
var errDicomNeedsUpload = dicomInvalid("DICOM files are imported through POST /v1/upload: " +
	"this request holds the whole file in memory and its size limit is too small for a series")

// isDicomFile reports whether a file is DICOM by its first bytes, of which 4
// KiB are enough: the DICM mark, or the bare data set of an old export. The
// file's name plays no part.
func isDicomFile(head []byte) bool {
	if dicom.Sniff(head) {
		return true
	}
	// A bare data set has no mark; the reader knows how one starts, and
	// refuses anything else before it reads on.
	_, err := dicom.Parse(bytes.NewReader(head[:min(len(head), dicomHeadBytes)]), dicom.Options{Pixels: dicom.StopBeforePixels})
	return !errors.Is(err, dicom.ErrNotDICOM)
}

// refuseDicomFile is the answer of a write that takes files but not DICOM
// ones: nil for any other file, and for every file while the module is off.
func (s *Server) refuseDicomFile(data []byte) error {
	if !s.featureEnabled(FeatureDicom) || !isDicomFile(data) {
		return nil
	}
	if err := s.dicomGuard(); err != nil {
		return err
	}
	return errDicomNeedsUpload
}

// isDicomFailure reports whether a conversion failed over a DICOM file, or one
// that claims to be: such an error is reported without the file's name.
func isDicomFailure(err error) bool {
	var refused *dicomError
	return errors.As(err, &refused) || errors.Is(err, dicom.ErrNotDICOM)
}

// dicomToMarkdown describes a DICOM file by its technical attributes.
// Identifying attributes and UIDs are always left out, free-text descriptions
// unless the configuration keeps them.
func (s *Server) dicomToMarkdown(data []byte) (string, conversionSignals, error) {
	if err := s.dicomGuard(); err != nil {
		return "", conversionSignals{}, err
	}
	in, err := dicom.Parse(bytes.NewReader(data), dicom.Options{
		Pixels: dicom.StopBeforePixels,
		Limits: dicom.Limits{MaxBytes: dicomTextMaxBytes, MaxInflatedBytes: dicomHeaderMaxInflated},
	})
	if err != nil {
		return "", conversionSignals{}, err // names offsets and tags, no values
	}
	var t dicomText
	t.b.WriteString("# DICOM image\n\nGenerated from the file's header; the pixels were not read.\n\n")
	if s.Dicom.KeepDescriptions {
		t.line("Study description", in.Tech.StudyDescription)
		t.line("Series description", in.Tech.SeriesDescription)
	}
	t.acquisition(&in.Tech)
	t.image(&in.Tech)
	t.line("Has pixel data", yesNo(in.HasPixelData))
	return strings.TrimSpace(t.b.String()), conversionSignals{Warnings: in.Warnings}, nil
}

// dicomText builds the description, one list item per attribute that has a
// value.
type dicomText struct{ b strings.Builder }

// line adds a value the server composed, or a text that is kept as it is
// written, such as a description. Even so it is one line of bounded length.
func (t *dicomText) line(label, value string) {
	if value = clipDicomText(value, dicomMaxDescription); value != "" {
		t.b.WriteString("- **" + label + ":** " + value + "\n")
	}
}

// attribute adds a short free text of the file.
func (t *dicomText) attribute(label, value string) {
	t.line(label, clipDicomText(value, dicomMaxAttribute))
}

// codes adds code strings; what is no valid code is left out.
func (t *dicomText) codes(label string, codes ...string) {
	t.attribute(label, strings.Join(dicomCodes(codes), ", "))
}

func (t *dicomText) number(label string, v *float64, unit string) {
	if v != nil {
		t.line(label, dicomNumber(*v)+" "+unit)
	}
}

func (t *dicomText) count(label string, v *int, unit string) {
	if v != nil {
		t.line(label, strconv.Itoa(*v)+" "+unit)
	}
}

// dicomPersonName is a name as it is written, in Latin letters if the file has
// them.
func dicomPersonName(n dicom.PersonName) string {
	name := strings.Join([]string{n.Prefix, n.Given, n.Middle, n.Family, n.Suffix}, " ")
	if strings.TrimSpace(name) == "" {
		name = n.Ideographic
	}
	return strings.Join(strings.Fields(name), " ")
}

// acquisition describes how the image was made.
func (t *dicomText) acquisition(tech *dicom.Technical) {
	t.codes("Modality", tech.Modality)
	t.codes("Body part", tech.BodyPartExamined)
	t.line("Study date", tech.StudyDate)
	t.codes("Image type", tech.ImageType...)
	t.attribute("Manufacturer", tech.Manufacturer)
	t.attribute("Model", tech.ManufacturerModelName)
	t.count("Series number", tech.SeriesNumber, "")
	t.count("Instance number", tech.InstanceNumber, "")
	t.number("Slice thickness", tech.SliceThickness, "mm")
	t.number("Spacing between slices", tech.SpacingBetweenSlices, "mm")
	t.line("Convolution kernel", strings.Join(dicomKernels(tech.ConvolutionKernel), ", "))
	t.number("Tube voltage", tech.KVP, "kV")
	t.count("Tube current", tech.XRayTubeCurrent, "mA")
	t.count("Exposure time", tech.ExposureTime, "ms")
	t.count("Exposure", tech.Exposure, "mAs")
	t.line("Contrast agent", tech.ContrastUsed.String())
	t.codes("Patient position", tech.PatientPosition)
	t.codes("View position", tech.ViewPosition)
	t.codes("Laterality", tech.Laterality)
	t.codes("Image laterality", tech.ImageLaterality)
}

// dicomSpacingNotes says what a pixel spacing measures: only one that holds
// in the patient gives an anatomical size.
var dicomSpacingNotes = map[dicom.SpacingBasis]string{
	dicom.SpacingPatient:  "in the patient",
	dicom.SpacingDetector: "at the detector, not an anatomical size",
	dicom.SpacingUnknown:  "the file does not say where it holds",
}

// image describes the pixels without reading them.
func (t *dicomText) image(tech *dicom.Technical) {
	t.count("Rows", tech.Rows, "")
	t.count("Columns", tech.Columns, "")
	t.count("Frames", tech.NumberOfFrames, "")
	if spacing, basis := tech.MeasurementSpacing(); spacing[0] > 0 {
		t.line("Pixel spacing (row, column)", dicomNumber(spacing[0])+", "+dicomNumber(spacing[1])+" mm, "+dicomSpacingNotes[basis])
	}
	t.count("Bits stored", tech.BitsStored, "")
	t.codes("Photometric interpretation", tech.PhotometricInterpretation)
	unit := dicomCode(tech.RescaleType)
	if tech.IsHounsfield() {
		unit = "Hounsfield units"
	}
	t.line("Pixel values", unit)
	t.line("Transfer syntax", tech.TransferSyntaxUID)
	t.line("Burned-in annotation", tech.BurnedInAnnotation.String())
	t.line("Recognizable visual features", tech.RecognizableVisualFeatures.String())
}

// dicomNumber writes a number as short as it is exact.
func dicomNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// yesNo is a condition in words.
func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

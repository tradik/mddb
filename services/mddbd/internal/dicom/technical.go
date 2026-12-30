package dicom

import "slices"

// Technical holds the attributes that describe the image and its acquisition.
//
// An attribute the file does not have, or has without a usable value, is "" for
// text, nil for pointers and slices; a zero in the file is a non-nil pointer to
// zero. Dates are "2006-01-02", times "15:04:05" (or shorter, as recorded).
//
// None of these fields is meant for a patient's identity, but descriptions are
// free text that people type into, and PS3.15 Annex E also lists the UIDs, dates
// and descriptions; see Instance.ProfileAttributes.
type Technical struct {
	TransferSyntaxUID string
	SOPClassUID       string
	SOPInstanceUID    string
	StudyInstanceUID  string
	SeriesInstanceUID string

	Modality              string
	ImageType             []string
	StudyDate             string
	StudyTime             string
	SeriesDate            string
	AcquisitionDate       string
	AcquisitionTime       string
	ContentDate           string
	ContentTime           string
	StudyDescription      string
	SeriesDescription     string
	SeriesNumber          *int
	InstanceNumber        *int
	BodyPartExamined      string
	Manufacturer          string
	ManufacturerModelName string
	// BurnedInAnnotation says whether identifying text is part of the image,
	// RecognizableVisualFeatures whether a person could be recognized from it.
	BurnedInAnnotation         Flag
	RecognizableVisualFeatures Flag

	// Geometry, in millimetres. Spacing pairs are row spacing (vertical), then
	// column spacing (horizontal).
	SliceThickness          *float64
	SpacingBetweenSlices    *float64
	PixelSpacing            *[2]float64
	ImagePositionPatient    *[3]float64
	ImageOrientationPatient *[6]float64
	FrameOfReferenceUID     string
	PatientPosition         string

	KVP               *float64
	ConvolutionKernel []string
	// ContrastUsed is FlagYes when a contrast agent is recorded and FlagNo when
	// the file says in words that there was none. The agent is free text and is
	// not returned. Most files without contrast say nothing, hence FlagUnknown.
	ContrastUsed Flag
	// Exposure is in mAs, ExposureTime in ms, XRayTubeCurrent in mA.
	Exposure        *int
	ExposureTime    *int
	XRayTubeCurrent *int

	// Projection X-ray. ImagerPixelSpacing is measured at the detector, not in
	// the patient; ask MeasurementSpacing which spacing a length may use.
	ImagerPixelSpacing                       *[2]float64
	EstimatedRadiographicMagnificationFactor *float64
	PixelSpacingCalibrationType              string
	ViewPosition                             string
	ImageLaterality                          string
	Laterality                               string
	PatientOrientation                       []string
	PresentationIntentType                   string
	DetectorType                             string
	PixelIntensityRelationship               string
	PixelIntensityRelationshipSign           *int

	Rows                      *int
	Columns                   *int
	NumberOfFrames            *int
	SamplesPerPixel           *int
	PhotometricInterpretation string
	PlanarConfiguration       *int
	BitsAllocated             *int
	BitsStored                *int
	HighBit                   *int
	PixelRepresentation       *int
	PixelPaddingValue         *int

	RescaleIntercept     *float64
	RescaleSlope         *float64
	RescaleType          string
	WindowCenter         []float64
	WindowWidth          []float64
	PresentationLUTShape string
	// HasVOILUT says the file has a VOI LUT Sequence. It is not applied.
	HasVOILUT bool
}

// Flag is an attribute that is yes, no or not stated.
type Flag int

// The zero Flag is FlagUnknown.
const (
	FlagUnknown Flag = iota
	FlagNo
	FlagYes
)

// String returns "yes", "no" or "unknown".
func (f Flag) String() string {
	switch f {
	case FlagYes:
		return "yes"
	case FlagNo:
		return "no"
	default:
		return "unknown"
	}
}

// SpacingBasis says where a pixel spacing holds.
type SpacingBasis string

const (
	// SpacingUnknown: there is no spacing, or nothing tells where it holds.
	SpacingUnknown SpacingBasis = "unknown"
	// SpacingPatient: the spacing holds in the patient; for a calibrated
	// projection image, only at the depth it was calibrated for.
	SpacingPatient SpacingBasis = "patient"
	// SpacingDetector: the spacing holds at the detector. Anatomy appears
	// magnified there, so it does not give an anatomical size.
	SpacingDetector SpacingBasis = "detector"
)

var (
	projectionModalities = []string{"CR", "DX", "RG", "MG", "IO", "PX", "XA", "RF"}
	calibrationTypes     = []string{"GEOMETRY", "FIDUCIAL"}
)

// MeasurementSpacing returns the row and column spacing in millimetres and what
// it may be used for. Only SpacingPatient supports a length or area in the
// patient. The rules for projection images are those of PS3.3 section 10.7.1.
func (t *Technical) MeasurementSpacing() ([2]float64, SpacingBasis) {
	pixel, hasPixel := positivePair(t.PixelSpacing)
	imager, hasImager := positivePair(t.ImagerPixelSpacing)
	switch {
	case hasPixel && slices.Contains(calibrationTypes, t.PixelSpacingCalibrationType):
		return pixel, SpacingPatient
	case hasPixel && hasImager && pixel != imager:
		// Differing values mean the image was corrected or calibrated.
		return pixel, SpacingPatient
	case hasImager:
		return imager, SpacingDetector
	case !hasPixel:
		return [2]float64{}, SpacingUnknown
	case slices.Contains(projectionModalities, t.Modality) || t.ImageOrientationPatient == nil:
		return pixel, SpacingUnknown
	default:
		return pixel, SpacingPatient
	}
}

func positivePair(p *[2]float64) ([2]float64, bool) {
	if p == nil || p[0] <= 0 || p[1] <= 0 {
		return [2]float64{}, false
	}
	return *p, true
}

// IsHounsfield says whether the rescaled pixel values are Hounsfield units: the
// file has a slope and an intercept and names HU, or is a CT image that names no
// other unit (PS3.3 section C.8.2.1).
func (t *Technical) IsHounsfield() bool {
	if t.RescaleSlope == nil || t.RescaleIntercept == nil {
		return false
	}
	return t.RescaleType == unitHounsfield || t.RescaleType == "" && t.Modality == "CT"
}

const unitHounsfield = "HU"

// rescale returns the modality transformation, the identity when there is none.
func (t *Technical) rescale() (slope, intercept float64) {
	if t.RescaleSlope == nil || t.RescaleIntercept == nil {
		return 1, 0
	}
	return *t.RescaleSlope, *t.RescaleIntercept
}

func (t *Technical) rescaled(stored int) float64 {
	slope, intercept := t.rescale()
	return float64(stored)*slope + intercept
}

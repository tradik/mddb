package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"mddb/internal/dicom"
)

// The attributes an import keeps of a header, checked and cut to size: every
// text in a file is untrusted input. A code is stored only in the form the
// standard gives it, so that nobody's name or sentence passes for one.

const (
	// dicomCodeChars and dicomMaxCode are what a code string (VR CS) may hold
	// (PS3.5 section 6.2).
	dicomCodeChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_ "
	dicomMaxCode   = 16
	// A convolution kernel is the maker's own name for a filter, such as B30f,
	// FC08-H or SHARP (C); some name a second value.
	dicomKernelChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_ +-./()"
	dicomMaxKernel   = 32
	dicomMaxKernels  = 4
)

// dicomPositionCode matches the codes of a patient who lies on the table.
var dicomPositionCode = regexp.MustCompile(`^[HF]F(S|P|DL|DR)$`)

// sliceHeader keeps the attributes that place a slice and describe its
// values. A position in space is kept only when it is usable.
func sliceHeader(t *dicom.Technical) *dicom.Instance {
	cut := dicom.Technical{
		SOPInstanceUID: strings.Clone(t.SOPInstanceUID), InstanceNumber: t.InstanceNumber, NumberOfFrames: t.NumberOfFrames,
		Modality: dicomCode(t.Modality), BurnedInAnnotation: t.BurnedInAnnotation, RecognizableVisualFeatures: t.RecognizableVisualFeatures,
		SliceThickness: t.SliceThickness, KVP: t.KVP, ContrastUsed: t.ContrastUsed,
		PixelSpacing: t.PixelSpacing, ImagerPixelSpacing: t.ImagerPixelSpacing,
		PixelSpacingCalibrationType: clipDicomText(t.PixelSpacingCalibrationType, dicomMaxAttribute),
		Rows:                        t.Rows, Columns: t.Columns, BitsStored: t.BitsStored, PixelRepresentation: t.PixelRepresentation,
		PhotometricInterpretation: clipDicomText(t.PhotometricInterpretation, dicomMaxAttribute),
		PixelPaddingValue:         t.PixelPaddingValue,
		RescaleSlope:              t.RescaleSlope, RescaleIntercept: t.RescaleIntercept,
		RescaleType: clipDicomText(t.RescaleType, dicomMaxAttribute),
	}
	if position := dicomCode(t.PatientPosition); dicomPositionCode.MatchString(position) {
		cut.PatientPosition = position
	}
	if kernels := dicomKernels(t.ConvolutionKernel); kernels != nil {
		cut.ConvolutionKernel = []string{strings.Clone(strings.Join(kernels, `\`))}
	}
	if isDicomUID(t.FrameOfReferenceUID) {
		cut.FrameOfReferenceUID = strings.Clone(t.FrameOfReferenceUID)
	}
	if g := dicom.OrderSeries([]*dicom.Instance{{Tech: *t}}).Geometry; g.MissingPlanes == 0 && !g.MultiFrame {
		cut.ImagePositionPatient, cut.ImageOrientationPatient = t.ImagePositionPatient, t.ImageOrientationPatient
	}
	return &dicom.Instance{Tech: cut}
}

// dicomRescale is the slope and intercept of a file, 1 and 0 when it lacks
// either.
func dicomRescale(t *dicom.Technical) (slope, intercept float64) {
	if t.RescaleSlope == nil || t.RescaleIntercept == nil {
		return 1, 0
	}
	return *t.RescaleSlope, *t.RescaleIntercept
}

// isDicomUID reports whether a UID has the form the standard gives it (PS3.5
// section 9): numbers separated by single dots. UIDs become parts of document
// keys, so nothing else is taken.
func isDicomUID(uid string) bool {
	if len(uid) > 64 {
		return false
	}
	for number := range strings.SplitSeq(uid, ".") {
		if !madeOf(number, "0123456789") {
			return false
		}
	}
	return true
}

// madeOf reports whether text is not empty and holds none but the given
// characters.
func madeOf(text, chars string) bool {
	return text != "" && strings.Trim(text, chars) == ""
}

// dicomCode is a code string, empty when it is not a valid one.
func dicomCode(code string) string {
	if code = strings.Trim(code, " "); len(code) > dicomMaxCode || !madeOf(code, dicomCodeChars) {
		return ""
	}
	return strings.Clone(code)
}

// dicomCodes keeps the valid ones of several code strings.
func dicomCodes(codes []string) (valid []string) {
	for _, code := range codes {
		if code = dicomCode(code); code != "" {
			valid = append(valid, code)
		}
	}
	return valid
}

// dicomKernels are the convolution kernels. One that does not look like a
// kernel drops all of them: half of a pair would pass for another kernel in a
// comparison.
func dicomKernels(kernels []string) []string {
	kernels = slices.DeleteFunc(slices.Clone(kernels), func(k string) bool { return k == "" })
	if len(kernels) == 0 || len(kernels) > dicomMaxKernels ||
		slices.ContainsFunc(kernels, func(k string) bool { return len(k) > dicomMaxKernel || !madeOf(k, dicomKernelChars) }) {
		return nil
	}
	return kernels
}

// clipDicomText is a text attribute on one line, without control and other
// invisible characters, cut to at most limit bytes. The result does not keep
// the memory of the text it is cut from.
func clipDicomText(text string, limit int) string {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	text = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf) {
			return -1
		}
		return r
	}, text)
	if len(text) > limit {
		text = strings.TrimSpace(strings.ToValidUTF8(text[:limit], ""))
	}
	return strings.Clone(text)
}

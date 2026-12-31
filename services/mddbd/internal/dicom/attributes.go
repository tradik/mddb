package dicom

import "fmt"

// attribute ties a tag of the data dictionary (PS3.6) to the field it fills.
type attribute struct {
	tag     tag
	keyword string
	set     setter
}

// attributes is every attribute the package reads, in tag order. Pixel Padding
// Value depends on Pixel Representation, which comes before it.
var attributes = []attribute{
	{0x00020010, "TransferSyntaxUID", uid(func(in *Instance) *string { return &in.Tech.TransferSyntaxUID })},
	{0x00080008, "ImageType", texts(func(in *Instance) *[]string { return &in.Tech.ImageType })},
	{0x00080016, "SOPClassUID", uid(func(in *Instance) *string { return &in.Tech.SOPClassUID })},
	{0x00080018, "SOPInstanceUID", uid(func(in *Instance) *string { return &in.Tech.SOPInstanceUID })},
	{0x00080020, "StudyDate", date(func(in *Instance) *string { return &in.Tech.StudyDate })},
	{0x00080021, "SeriesDate", date(func(in *Instance) *string { return &in.Tech.SeriesDate })},
	{0x00080022, "AcquisitionDate", date(func(in *Instance) *string { return &in.Tech.AcquisitionDate })},
	{0x00080023, "ContentDate", date(func(in *Instance) *string { return &in.Tech.ContentDate })},
	{0x00080030, "StudyTime", clock(func(in *Instance) *string { return &in.Tech.StudyTime })},
	{0x00080032, "AcquisitionTime", clock(func(in *Instance) *string { return &in.Tech.AcquisitionTime })},
	{0x00080033, "ContentTime", clock(func(in *Instance) *string { return &in.Tech.ContentTime })},
	{0x00080050, "AccessionNumber", text(func(in *Instance) *string { return &in.Identity.AccessionNumber })},
	{0x00080060, "Modality", text(func(in *Instance) *string { return &in.Tech.Modality })},
	{0x00080068, "PresentationIntentType", text(func(in *Instance) *string { return &in.Tech.PresentationIntentType })},
	{0x00080070, "Manufacturer", text(func(in *Instance) *string { return &in.Tech.Manufacturer })},
	{0x00080080, "InstitutionName", text(func(in *Instance) *string { return &in.Identity.InstitutionName })},
	{0x00080090, "ReferringPhysicianName", personName(func(in *Instance) *PersonName { return &in.Identity.ReferringPhysicianName })},
	{0x00081030, "StudyDescription", text(func(in *Instance) *string { return &in.Tech.StudyDescription })},
	{0x0008103E, "SeriesDescription", text(func(in *Instance) *string { return &in.Tech.SeriesDescription })},
	{0x00081090, "ManufacturerModelName", text(func(in *Instance) *string { return &in.Tech.ManufacturerModelName })},
	{0x00100010, "PatientName", personName(func(in *Instance) *PersonName { return &in.Identity.PatientName })},
	{0x00100020, "PatientID", text(func(in *Instance) *string { return &in.Identity.PatientID })},
	{0x00100021, "IssuerOfPatientID", text(func(in *Instance) *string { return &in.Identity.IssuerOfPatientID })},
	{0x00100030, "PatientBirthDate", date(func(in *Instance) *string { return &in.Identity.PatientBirthDate })},
	{0x00100040, "PatientSex", text(func(in *Instance) *string { return &in.Identity.PatientSex })},
	{0x00101010, "PatientAge", text(func(in *Instance) *string { return &in.Identity.PatientAge })},
	{0x00101020, "PatientSize", decimal(func(in *Instance) **float64 { return &in.Identity.PatientSize })},
	{0x00101030, "PatientWeight", decimal(func(in *Instance) **float64 { return &in.Identity.PatientWeight })},
	{0x00180010, "ContrastBolusAgent", textual(setContrast)},
	{0x00180015, "BodyPartExamined", text(func(in *Instance) *string { return &in.Tech.BodyPartExamined })},
	{0x00180050, "SliceThickness", decimal(func(in *Instance) **float64 { return &in.Tech.SliceThickness })},
	{0x00180060, "KVP", decimal(func(in *Instance) **float64 { return &in.Tech.KVP })},
	{0x00180088, "SpacingBetweenSlices", decimal(func(in *Instance) **float64 { return &in.Tech.SpacingBetweenSlices })},
	{0x00181114, "EstimatedRadiographicMagnificationFactor", decimal(func(in *Instance) **float64 { return &in.Tech.EstimatedRadiographicMagnificationFactor })},
	{0x00181150, "ExposureTime", integer(func(in *Instance) **int { return &in.Tech.ExposureTime })},
	{0x00181151, "XRayTubeCurrent", integer(func(in *Instance) **int { return &in.Tech.XRayTubeCurrent })},
	{0x00181152, "Exposure", integer(func(in *Instance) **int { return &in.Tech.Exposure })},
	{0x00181164, "ImagerPixelSpacing", pair(func(in *Instance) **[2]float64 { return &in.Tech.ImagerPixelSpacing })},
	{0x00181210, "ConvolutionKernel", texts(func(in *Instance) *[]string { return &in.Tech.ConvolutionKernel })},
	{0x00185100, "PatientPosition", text(func(in *Instance) *string { return &in.Tech.PatientPosition })},
	{0x00185101, "ViewPosition", text(func(in *Instance) *string { return &in.Tech.ViewPosition })},
	{0x00187004, "DetectorType", text(func(in *Instance) *string { return &in.Tech.DetectorType })},
	{0x0020000D, "StudyInstanceUID", uid(func(in *Instance) *string { return &in.Tech.StudyInstanceUID })},
	{0x0020000E, "SeriesInstanceUID", uid(func(in *Instance) *string { return &in.Tech.SeriesInstanceUID })},
	{0x00200011, "SeriesNumber", integer(func(in *Instance) **int { return &in.Tech.SeriesNumber })},
	{0x00200013, "InstanceNumber", integer(func(in *Instance) **int { return &in.Tech.InstanceNumber })},
	{0x00200020, "PatientOrientation", texts(func(in *Instance) *[]string { return &in.Tech.PatientOrientation })},
	{0x00200032, "ImagePositionPatient", vector(3, func(in *Instance, v []float64) { in.Tech.ImagePositionPatient = (*[3]float64)(v) })},
	{0x00200037, "ImageOrientationPatient", vector(6, func(in *Instance, v []float64) { in.Tech.ImageOrientationPatient = (*[6]float64)(v) })},
	{0x00200052, "FrameOfReferenceUID", uid(func(in *Instance) *string { return &in.Tech.FrameOfReferenceUID })},
	{0x00200060, "Laterality", text(func(in *Instance) *string { return &in.Tech.Laterality })},
	{0x00200062, "ImageLaterality", text(func(in *Instance) *string { return &in.Tech.ImageLaterality })},
	{0x00280002, "SamplesPerPixel", short(func(in *Instance) **int { return &in.Tech.SamplesPerPixel })},
	{0x00280004, "PhotometricInterpretation", text(func(in *Instance) *string { return &in.Tech.PhotometricInterpretation })},
	{0x00280006, "PlanarConfiguration", short(func(in *Instance) **int { return &in.Tech.PlanarConfiguration })},
	{0x00280008, "NumberOfFrames", integer(func(in *Instance) **int { return &in.Tech.NumberOfFrames })},
	{0x00280010, "Rows", short(func(in *Instance) **int { return &in.Tech.Rows })},
	{0x00280011, "Columns", short(func(in *Instance) **int { return &in.Tech.Columns })},
	{0x00280030, "PixelSpacing", pair(func(in *Instance) **[2]float64 { return &in.Tech.PixelSpacing })},
	{0x00280100, "BitsAllocated", short(func(in *Instance) **int { return &in.Tech.BitsAllocated })},
	{0x00280101, "BitsStored", short(func(in *Instance) **int { return &in.Tech.BitsStored })},
	{0x00280102, "HighBit", short(func(in *Instance) **int { return &in.Tech.HighBit })},
	{0x00280103, "PixelRepresentation", short(func(in *Instance) **int { return &in.Tech.PixelRepresentation })},
	{0x00280120, "PixelPaddingValue", word(func(in *Instance) **int { return &in.Tech.PixelPaddingValue }, signedPixels)},
	{0x00280301, "BurnedInAnnotation", flag(func(in *Instance) *Flag { return &in.Tech.BurnedInAnnotation })},
	{0x00280302, "RecognizableVisualFeatures", flag(func(in *Instance) *Flag { return &in.Tech.RecognizableVisualFeatures })},
	{0x00280A02, "PixelSpacingCalibrationType", text(func(in *Instance) *string { return &in.Tech.PixelSpacingCalibrationType })},
	{0x00281040, "PixelIntensityRelationship", text(func(in *Instance) *string { return &in.Tech.PixelIntensityRelationship })},
	{0x00281041, "PixelIntensityRelationshipSign", word(func(in *Instance) **int { return &in.Tech.PixelIntensityRelationshipSign }, func(*Instance) bool { return true })},
	{0x00281050, "WindowCenter", decimals(func(in *Instance) *[]float64 { return &in.Tech.WindowCenter })},
	{0x00281051, "WindowWidth", decimals(func(in *Instance) *[]float64 { return &in.Tech.WindowWidth })},
	{0x00281052, "RescaleIntercept", decimal(func(in *Instance) **float64 { return &in.Tech.RescaleIntercept })},
	{0x00281053, "RescaleSlope", decimal(func(in *Instance) **float64 { return &in.Tech.RescaleSlope })},
	{0x00281054, "RescaleType", text(func(in *Instance) *string { return &in.Tech.RescaleType })},
	{0x20500020, "PresentationLUTShape", text(func(in *Instance) *string { return &in.Tech.PresentationLUTShape })},
}

// kept marks the tags whose values are read into memory.
var kept = func() map[tag]bool {
	m := map[tag]bool{tagCharacterSet: true}
	for _, a := range attributes {
		m[a.tag] = true
	}
	return m
}()

func signedPixels(in *Instance) bool {
	return in.Tech.PixelRepresentation != nil && *in.Tech.PixelRepresentation == 1
}

// fill converts the collected values. A value that breaks its format is left out
// with a warning: one bad optional attribute should not cost the whole file.
func (d *decoder) fill(f *filler) {
	for _, a := range attributes {
		raw := d.values[a.tag]
		if len(raw) > 0 && !a.set(f, raw) {
			d.warn(fmt.Sprintf("%s %s has an invalid value and was left out", a.keyword, a.tag))
		}
	}
	t := &d.inst.Tech
	if t.HasVOILUT && len(t.WindowCenter) == 0 {
		d.warn("the VOI LUT is not applied; previews use a window computed from the pixel range")
	}
}

func (d *decoder) newFiller(enc encoding) *filler {
	decode, warning := textDecoderFor(trimPadding(d.values[tagCharacterSet]))
	if warning != "" {
		d.warn(warning)
	}
	return &filler{inst: d.inst, order: enc.order, decode: decode}
}

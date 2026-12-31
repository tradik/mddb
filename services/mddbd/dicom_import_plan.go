package main

import (
	"cmp"
	"math"
	"net/http"
	"slices"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// Which images of a series are stored as one volume. A series can hold images
// that do not fit the others, a localizer among the slices for one: the
// largest group of images alike is stored, the rest is reported.

// dicomFormatTolerance is how much spacings, as a fraction, and direction
// components may differ within a series: files round them.
const dicomFormatTolerance = 1e-3

// dicomVolumePlan is a group of images with the same size, value format and
// orientation.
type dicomVolumePlan struct {
	header volume.Manifest
	// calibrated: the rescaled values are Hounsfield units.
	calibrated bool
	images     []*dicomImage // in order of position after order
	geometry   dicom.Geometry
}

// planDicomSeries groups the images of a series. plan is the group to store,
// or all images when no pixels can be read; stored says which. rest are the
// images whose pixels are left out of plan.
func planDicomSeries(series *dicomImportSeries) (plan *dicomVolumePlan, stored bool, rest []*dicomImage) {
	var plans []*dicomVolumePlan
	for _, image := range series.images {
		if image.obstacle != nil {
			rest = append(rest, image)
			continue
		}
		plans = addToDicomPlans(plans, newDicomVolumePlan(image, series.modality))
	}
	if len(plans) == 0 {
		plan = &dicomVolumePlan{images: rest}
		plan.order()
		return plan, false, nil
	}
	plan = slices.MaxFunc(plans, func(a, b *dicomVolumePlan) int { return cmp.Compare(len(a.images), len(b.images)) })
	for _, p := range plans {
		if p == plan {
			continue
		}
		for _, image := range p.images {
			image.obstacle = dicomInvalid("its size, value format or orientation differs from the rest of the series")
			rest = append(rest, image)
		}
	}
	plan.order()
	return plan, true, rest
}

// addToDicomPlans joins a plan of one image to the group it fits, or starts
// one.
func addToDicomPlans(plans []*dicomVolumePlan, single *dicomVolumePlan) []*dicomVolumePlan {
	i := slices.IndexFunc(plans, single.sameFormat)
	if i < 0 {
		return append(plans, single)
	}
	home := plans[i]
	home.images = append(home.images, single.images...)
	home.header.PaddingValue = cmp.Or(home.header.PaddingValue, single.header.PaddingValue)
	return plans
}

// newDicomVolumePlan describes the volume an image belongs to.
func newDicomVolumePlan(image *dicomImage, modality string) *dicomVolumePlan {
	t := &image.header.Tech
	h := volume.Manifest{
		Modality: modality, Rows: *t.Rows, Cols: *t.Columns, BitsStored: *t.BitsStored,
		Signed: *t.PixelRepresentation == 1, PhotometricInterpretation: t.PhotometricInterpretation,
		PaddingValue: t.PixelPaddingValue, FrameOfReferenceUid: t.FrameOfReferenceUID,
		Geometry: dicomVolumeGeometry(t.ImageOrientationPatient),
	}
	if h.PhotometricInterpretation == "" {
		h.PhotometricInterpretation = "MONOCHROME2" // what the reader assumes
	}
	if spacing, basis := t.MeasurementSpacing(); spacing[0] > 0 {
		h.PixelSpacing = &volume.PixelSpacing{Row: spacing[0], Col: spacing[1], Anatomical: basis == dicom.SpacingPatient}
	}
	return &dicomVolumePlan{
		header: h, images: []*dicomImage{image},
		calibrated: modality == "CT" && t.IsHounsfield(),
	}
}

// dicomVolumeGeometry places the image axes in space, nil without an
// orientation. Files round the direction cosines, so they are made exactly
// perpendicular and of length 1. sliceHeader dropped unusable ones.
func dicomVolumeGeometry(o *[6]float64) *volume.Geometry {
	if o == nil {
		return nil
	}
	row, column := unitVector(volume.Vector(o[:3])), volume.Vector(o[3:])
	along := row[0]*column[0] + row[1]*column[1] + row[2]*column[2]
	for i := range column {
		column[i] -= along * row[i]
	}
	column = unitVector(column)
	return &volume.Geometry{RowDirection: row, ColDirection: column, SliceNormal: volume.Vector{
		row[1]*column[2] - row[2]*column[1],
		row[2]*column[0] - row[0]*column[2],
		row[0]*column[1] - row[1]*column[0],
	}}
}

func unitVector(v volume.Vector) volume.Vector {
	length := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	return volume.Vector{v[0] / length, v[1] / length, v[2] / length}
}

// sameFormat reports whether two images can be slices of one volume.
func (p *dicomVolumePlan) sameFormat(q *dicomVolumePlan) bool {
	a, b := p.header, q.header
	return p.calibrated == q.calibrated && a.Rows == b.Rows && a.Cols == b.Cols &&
		a.BitsStored == b.BitsStored && a.Signed == b.Signed &&
		a.PhotometricInterpretation == b.PhotometricInterpretation &&
		a.FrameOfReferenceUid == b.FrameOfReferenceUid &&
		(a.PaddingValue == nil || b.PaddingValue == nil || *a.PaddingValue == *b.PaddingValue) &&
		sameDicomSpacing(a.PixelSpacing, b.PixelSpacing) && sameDicomDirections(a.Geometry, b.Geometry)
}

func sameDicomSpacing(a, b *volume.PixelSpacing) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Anatomical == b.Anatomical &&
		math.Abs(a.Row-b.Row) <= dicomFormatTolerance*a.Row && math.Abs(a.Col-b.Col) <= dicomFormatTolerance*a.Col
}

func sameDicomDirections(a, b *volume.Geometry) bool {
	if a == nil || b == nil {
		return a == b
	}
	for i := range a.RowDirection {
		if math.Abs(a.RowDirection[i]-b.RowDirection[i]) > dicomFormatTolerance ||
			math.Abs(a.ColDirection[i]-b.ColDirection[i]) > dicomFormatTolerance {
			return false
		}
	}
	return true
}

// order sorts the images by position, or by instance number when they have
// none, and measures how they lie.
func (p *dicomVolumePlan) order() {
	byHeader := make(map[*dicom.Instance]*dicomImage, len(p.images))
	headers := make([]*dicom.Instance, len(p.images))
	for i, image := range p.images {
		headers[i], byHeader[image.header] = image.header, image
	}
	ordered := dicom.OrderSeries(headers)
	p.geometry = ordered.Geometry
	p.images = make([]*dicomImage, len(headers))
	for i, header := range ordered.Instances {
		p.images[i] = byHeader[header]
	}
}

// frames counts the slices of the plan.
func (p *dicomVolumePlan) frames() int {
	n := 0
	for _, image := range p.images {
		n += image.frames
	}
	return n
}

// slice is the manifest entry of one frame, counted from 0.
func (p *dicomVolumePlan) slice(image *dicomImage, frame int) volume.Slice {
	t := &image.header.Tech
	slice := volume.Slice{SopHash: volume.SopHash(t.SOPInstanceUID, frame+1)}
	slice.RescaleSlope, slice.RescaleIntercept = dicomRescale(t)
	slice.Hounsfield = p.calibrated
	if t.BurnedInAnnotation != dicom.FlagUnknown {
		slice.BurnedIn = t.BurnedInAnnotation.String()
	}
	switch {
	case p.header.Geometry != nil:
		slice.ImagePosition = *t.ImagePositionPatient
	case t.InstanceNumber != nil:
		// Without a place in space: by instance number, then frame.
		slice.Position = float64(*t.InstanceNumber) * volume.MaxSlices
		fallthrough
	default:
		slice.Position += float64(frame)
	}
	return slice
}

// kept are the slices of a stored volume that the plan does not replace. The
// plan has at most volume.MaxSlices frames.
func (p *dicomVolumePlan) kept(stored *volume.Manifest) []volume.Slice {
	replaced := map[string]bool{}
	for _, image := range p.images {
		for frame := range image.frames {
			replaced[volume.SopHash(image.header.Tech.SOPInstanceUID, frame+1)] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(stored.Slices), func(s volume.Slice) bool { return replaced[s.SopHash] })
}

var errDicomTooManySlices = dicomErrorf(http.StatusRequestEntityTooLarge, "the series is too large: more than %d slices", volume.MaxSlices)

// checkDicomSeriesSize refuses a series of too many slices or bytes.
func checkDicomSeriesSize(header *volume.Manifest, slices int, maxBytes int64) error {
	if slices > volume.MaxSlices {
		return errDicomTooManySlices
	}
	if perSlice := 2 * int64(header.Rows) * int64(header.Cols); perSlice > maxBytes/int64(slices) {
		return dicomErrorf(http.StatusRequestEntityTooLarge,
			"the series is too large: more than %d bytes of pixels (%s)", maxBytes, dicomMaxSeriesBytesEnv)
	}
	return nil
}

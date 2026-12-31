package main

import "strings"

// The generated text of the study and series documents.

// dicomNumbers joins numbers with a backslash, as DICOM does.
func dicomNumbers(values []float64) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = dicomNumber(v)
	}
	return strings.Join(parts, `\`)
}

// dicomDocText starts a document: a title and the lines both kinds share. Who
// the patient is stays in the metadata, also when it is kept: text is quoted
// in snippets, indexed and sent to clients that may not see it.
func dicomDocText(kind string, m dicomMeta) *dicomText {
	t := &dicomText{}
	title := strings.Join(m[dicomMetaModality], ", ") + " " + kind
	if parts := m[dicomMetaBodyPart]; len(parts) > 0 {
		title += " of " + strings.Join(parts, ", ")
	}
	if date := m.text(dicomMetaStudyDate); date != "" {
		title += ", " + date
	}
	t.b.WriteString("# " + title + "\n\nGenerated from the technical attributes of the images.\n\n")
	for _, line := range [][2]string{
		{"Description", dicomMetaDescription}, {"Modality", dicomMetaModality}, {"Body part", dicomMetaBodyPart},
		{"Study date", dicomMetaStudyDate},
	} {
		t.line(line[0], strings.Join(m[line[1]], ", "))
	}
	return t
}

func dicomStudyText(m dicomMeta) string {
	return strings.TrimSpace(dicomDocText("study", m).b.String())
}

func dicomSeriesText(m dicomMeta) string {
	t := dicomDocText("series", m)
	withUnit := func(label, key, unit string) {
		if v := m.text(key); v != "" {
			t.line(label, strings.ReplaceAll(v, `\`, ", ")+" "+unit)
		}
	}
	t.line("Slices", m.text(dicomMetaSliceCount))
	withUnit("Slice thickness", dicomMetaSliceThickness, "mm")
	withUnit("Pixel spacing (row, column)", dicomMetaPixelSpacing, "mm")
	withUnit("Coverage", dicomMetaCoverageMm, "mm")
	t.line("Convolution kernel", m.text(dicomMetaKernel))
	withUnit("Tube voltage", dicomMetaKvp, "kV")
	t.line("Contrast agent", m.text(dicomMetaContrast))
	t.line("Geometry issues", strings.Join(m[dicomMetaGeometryIssues], ", "))
	unit := "not calibrated"
	if m.flag(dicomMetaCalibrated) {
		unit = "Hounsfield units"
	}
	t.line("Pixel values", unit)
	t.line("Burned-in annotation", m.text(dicomMetaBurnedIn))
	pixels := "stored"
	switch {
	case !m.flag(dicomMetaHasPixels):
		pixels = "not stored"
	case !m.imported():
		pixels = "being imported"
	}
	t.line("Pixels", pixels)
	return strings.TrimSpace(t.b.String())
}

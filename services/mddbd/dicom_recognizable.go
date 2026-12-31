package main

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// Whether a person could be recognized from a series: a surface made from
// thin slices of a head shows the face. The file may say so (0028,0302), most
// do not; then the part of the body decides. The manifest of the pixels holds
// the state, and what is decided about a series is decided from it, as with
// burned-in text (dicom_burnedin.go).

// dicomFaceParts are the body parts whose images hold a face, or enough of it.
var dicomFaceParts = []string{
	"HEAD", "SKULL", "BRAIN", "FACE", "NECK", "HEADNECK", "ORBIT", "JAW", "MAXILLA", "MANDIBLE", "TMJ", "SINUS", "NASOPHARYNX",
}

func isFacePart(code string) bool { return slices.Contains(dicomFaceParts, code) }

// volumeRecognizable is the state of a stored series: yes, no or unknown.
func volumeRecognizable(m *volume.Manifest) string {
	return cmp.Or(m.Recognizable, dicomTextUnknown)
}

// dicomRecognizableWarning goes with every picture of a series whose state is
// yes. It is the value of a header, so it is ASCII without line breaks.
const dicomRecognizableWarning = "This series shows a head or face and can identify the person."

// recognizableWarning is what a reader has to know about a state, empty when
// there is nothing.
func recognizableWarning(state string) string {
	if state == dicomBurnedInYes {
		return dicomRecognizableWarning
	}
	return ""
}

// setDicomPrivacyHeaders says in the headers of a picture whether a person
// could be recognized from the series, and gives its warnings, which may be
// empty, as one.
func setDicomPrivacyHeaders(h http.Header, recognizable string, warnings ...string) {
	h.Set("X-Dicom-Recognizable", recognizable)
	if text := joinDicomWarnings(append(warnings, recognizableWarning(recognizable))...); text != "" {
		h.Set("X-Dicom-Warning", text)
	}
}

// joinDicomWarnings puts the sentences that are not empty behind each other.
func joinDicomWarnings(warnings ...string) string {
	return strings.Join(slices.DeleteFunc(warnings, func(text string) bool { return text == "" }), " ")
}

// checkRecognizable refuses a picture for an MCP client when a file of the
// series itself declares that a person can be recognized from it. The setting
// for burned-in text decides, whose allow serves everything. A yes that was
// concluded from the part of the body only gets the warning.
func (p dicomBurnedInPolicy) checkRecognizable(declared bool) error {
	if !declared || p == dicomBurnedInAllow {
		return nil
	}
	return dicomErrorf(http.StatusForbidden,
		"The source declares that a person can be recognized from the images of this series. "+
			"The server does not give such images to MCP clients (%s).", dicomBurnedInEnv)
}

// declaresRecognizable reports whether a file of the series says yes.
func declaresRecognizable(series *dicomImportSeries) bool {
	return slices.ContainsFunc(series.images, func(image *dicomImage) bool {
		return image.header.Tech.RecognizableVisualFeatures == dicom.FlagYes
	})
}

// recognizableOf is the state of the images of an upload together. It is yes
// when one of them says so, or says nothing and shows a face part; no when all
// say no and none does. The body parts of the files count next to the one the
// caller gives.
func (im *dicomImport) recognizableOf(series *dicomImportSeries) string {
	face := series.showsFace || isFacePart(im.req.bodyPart)
	state := dicomBurnedInNo
	if face {
		state = dicomTextUnknown
	}
	for _, image := range series.images {
		said := image.header.Tech.RecognizableVisualFeatures
		if said == dicom.FlagYes || said == dicom.FlagUnknown && face {
			return dicomBurnedInYes
		}
		state = combineBurnedIn(state, said.String())
	}
	return state
}

// statedOrEmpty is a state as the manifest has it: unknown is not stated.
func statedOrEmpty(state string) string {
	if state == dicomTextUnknown {
		return ""
	}
	return state
}

package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"mddb/internal/describe"
	"mddb/internal/dicom"
	"mddb/internal/volume"
)

// What a describing model gets: images of the chosen slices, and a text made
// here from a fixed set of facts. Nothing else about the series goes along: no
// document key, no UID, no date, no subject and no description. A new fact has
// to be added to prompt, and to TestDescribeSendsNothingElse.

// dicomDescribeMaxEdge is the longest side of an image that is sent, in pixels.
const dicomDescribeMaxEdge = 512

// dicomDescribeRules are the instructions every call begins with.
const dicomDescribeRules = "You describe medical images for a person who will review your text. " +
	"Describe in neutral words which structures are visible and how the given slices differ from each other. " +
	"Do not give a diagnosis or name a disease as present. Do not give advice on treatment or on further examinations. " +
	"Do not try to identify the person, do not name anybody, and do not repeat text that is visible in an image. " +
	"Say so where you are uncertain, or where the images do not show enough. " +
	"Refer to a slice by the number given with it. Write plain text without headings, links or images."

// dicomOutgoing is what is sent, and what is stored about it.
type dicomOutgoing struct {
	images            []describe.Image
	indexes           []int
	window            dicom.Window
	modality          string
	bodyPart, spacing string
	digest, warning   string
	// layout is how the images were turned, nil when they are as stored.
	layout *dicomReadingLayout
}

// dicomImagesToDescribe draws the images of a request, after the series was
// found to be one whose images may be sent.
func (s *Server) dicomImagesToDescribe(ctx context.Context, req *dicomDescribeRequest) (*dicomOutgoing, error) {
	doc, err := s.loadDicomSeriesDoc(ctx, req.Collection, req.Key)
	if err != nil {
		return nil, err
	}
	bodyPart := dicomCode(first(doc.Meta[dicomMetaBodyPart]))
	mask, err := s.seriesMask(ctx, req.Collection, req.Key, req.Mask)
	if err != nil {
		return nil, err
	}
	var outgoing *dicomOutgoing
	err = s.readDicomSeries(ctx, req.Collection, req.Key, func(series *dicomSeries) (err error) {
		m := series.manifest
		outgoing = &dicomOutgoing{modality: dicomCode(m.Modality), bodyPart: bodyPart, digest: dicomSeriesDigest(m), layout: readingLayout(m.Geometry)}
		if err = mask.fits(m); err == nil {
			outgoing.warning, err = s.mayDescribe(m, bodyPart, req.AllowRecognizable)
		}
		if err != nil {
			return err
		}
		if m.Geometry != nil && m.SliceSpacing > 0 {
			outgoing.spacing = dicomNumber(m.SliceSpacing)
		}
		if outgoing.indexes = req.Slices; req.Slices == nil {
			outgoing.indexes = spreadSlices(mask.slices(m), req.Count)
		}
		return outgoing.draw(ctx, series, &req.image)
	})
	return outgoing, err
}

// mayDescribe refuses a series whose images must not be sent. It returns what
// the caller has to know about one that may be. The states of the manifest
// decide, as for every image; a person who corrects the body part to one with a
// face is believed as well.
func (s *Server) mayDescribe(m *volume.Manifest, bodyPart string, allowRecognizable bool) (warning string, err error) {
	state := slicesBurnedIn(m.Slices)
	decision := s.Dicom.BurnedIn.decide(state)
	switch {
	case state == dicomBurnedInYes:
		return "", dicomReasonError(http.StatusConflict, "burnedIn",
			"the source marks images of this series as containing burned-in text, which may identify a person: they are not sent to a model")
	case decision.Refused:
		return "", dicomReasonError(http.StatusConflict, "burnedIn",
			"the source does not say whether these images contain burned-in text, and %s=%s keeps them here", dicomBurnedInEnv, s.Dicom.BurnedIn)
	case !allowRecognizable && (volumeRecognizable(m) == dicomBurnedInYes || isFacePart(bodyPart)):
		return "", dicomReasonError(http.StatusConflict, "recognizable",
			"this series shows a head or face, or its source says that the person can be recognized: "+
				"its images are sent only when the request has allowRecognizable: true")
	}
	return decision.Warning, nil
}

// slices are those the mask reaches, or all of the series without one.
func (m *dicomMask) slices(series *volume.Manifest) dicomRange {
	if m == nil {
		return dicomRange{End: len(series.Slices)}
	}
	bounds, _ := m.Mask.Bounds() // a stored mask has voxels
	return dicomRange(bounds.Slices)
}

// spreadSlices divides a range into count equal parts and takes the middle of
// each; every slice of a range that is shorter.
func spreadSlices(within dicomRange, count int) []int {
	size := within.End - within.Start
	count = min(count, size)
	indexes := make([]int, count)
	for i := range indexes {
		indexes[i] = within.Start + (2*i+1)*size/(2*count)
	}
	return indexes
}

// draw makes the images, turned the way they are read, all with one window so
// that they can be compared: the one asked for, or that of the slice in the
// middle.
func (d *dicomOutgoing) draw(ctx context.Context, series *dicomSeries, req *dicomImageRequest) error {
	m := series.manifest
	all := func(index int) (*dicom.Instance, error) {
		return series.instance(index, dicomRange{End: m.Rows}, dicomRange{End: m.Cols})
	}
	in, err := all(d.indexes[len(d.indexes)/2])
	if err == nil {
		d.window, err = req.window(in)
	}
	if err != nil {
		return err
	}
	for _, index := range d.indexes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if in, err = all(index); err != nil {
			return err
		}
		img, err := in.Render(dicom.RenderOptions{Window: &d.window, MaxEdge: req.MaxSize})
		var png []byte
		if err == nil {
			png, err = encodeDicomPNG(d.layout.turn(img))
		}
		if err != nil {
			return err
		}
		// Counted from 1, as the panel shows slices.
		d.images = append(d.images, describe.Image{Caption: fmt.Sprintf("Slice %d:", index+1), PNG: png})
	}
	return nil
}

// prompt is the text that goes with the images.
func (d *dicomOutgoing) prompt(req *dicomDescribeRequest) string {
	var b strings.Builder
	line := func(name, value, unit string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s%s\n", name, value, unit)
		}
	}
	line("Modality", d.modality, "")
	line("Body part", d.bodyPart, "")
	line("Distance between neighbouring slices", d.spacing, " mm")
	line("Write in the language with this BCP 47 tag", req.Language, "")
	line("The reader asks for attention to", req.Focus, "")
	b.WriteString(d.layout.sentence() + ", each after its slice number.")
	return b.String()
}

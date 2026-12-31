package main

import (
	"fmt"
	"testing"

	"mddb/internal/locate"
	"mddb/internal/phantom"
)

// The calls that check the output schemas of the tools that find and review
// organs. Every property a schema declares must turn up in one of the answers,
// so the phantoms here have one of everything.

const (
	outputLiver     = "dicom/91/1" // cut off, with a lesion
	outputLiverMask = outputLiver + dicomMasksOf + "liver"
	outputOther     = "dicom/92/1"
	outputFilled    = "dicom/93/1" // a kidney full of contrast agent
	dicomMasksOf    = "/masks/"
	outputFat       = "dicom/94/1"
	outputUneven    = "dicom/95/1"
	outputEnhanced  = "dicom/96/1"
	outputLatest    = "dicom/97/1" // the last date of the uneven liver
	outputKidney    = regLater + dicomMasksOf + "left-kidney"
)

// outputOrgans stores the phantoms once and opens the module without
// authentication for one call.
func outputOrgans(t *testing.T, s *Server) func() {
	t.Helper()
	features, config := s.Features, s.Dicom
	switchModules(t, s, FeatureDicom)
	s.Dicom.AllowNoAuth, s.Dicom.McpIdentifiers, s.Dicom.McpSegmenter = true, true, true
	undo := func() { s.Features, s.Dicom = features, config }
	if _, err := s.loadDocByRef("docs", outputLiver, dicomDocumentLang); err == nil {
		return undo
	}
	// The left kidney of one person loses a part at the later date, and shows
	// another one that was hidden at the first.
	stone, low, high := revBall(60, -20, -72, 2), revBall(54, -20, -118, 12), revBall(54, -20, -26, 12)
	first := revStore(t, s, serKey, revFirst, phantom.Plain(), -90, [3]float64{}, stone, low)
	second := revStore(t, s, regLater, revSecond, phantom.Plain(), -90, regMove, revBall(60, -20, -68, 3), high)
	for _, m := range [][2]string{{serKey, first}, {regLater, second}} {
		foci := revAsk(t, s, m[0], m[1], "").DenseFoci
		revExtract(t, s, m[0], m[1], &foci[0], "")
		if at := foci[0].Centre; m[0] == serKey {
			outputCentre["slice"], outputCentre["row"], outputCentre["column"] = at.Slice, at.Row, at.Column
		}
	}
	demStudy(t, s, "dicom/"+revFirst+"/1", "S1", "M", "50-54")
	phaOrgan(t, s, regLater, locate.RightKidney)
	seen := revAsk(t, s, regLater, second, "").DenseFoci[0]
	decPut(t, s, "alice", "/v1/add", regLater+"/findings/focus-left-kidney"+centrePlace(seen.Centre), "confirmed", "")
	outputStudy(t, s, revSecond, "S1")
	revStore(t, s, outputFilled, "2024-07-10", phantom.Plain(), 400, [3]float64{})
	// The liver of two others.
	b := novBody(25)
	b.High = 40
	for key, body := range map[string]*phantom.Body{outputLiver: b, outputOther: phantom.Plain()} {
		c := phaCT(body, phantom.Supine)
		c.meta[dicomMetaSubjectID], c.meta[dicomMetaStudyDate] = "of "+key, revFirst
		c.meta[metaParent] = "dicom/" + key[6:8]
		c.store(t, s, "docs", key)
		demStudy(t, s, key, "of "+key, "F", "40-44")
	}
	phaOrgan(t, s, outputLiver, locate.Liver)
	phaOrgan(t, s, outputOther, locate.Liver)
	for key, date := range map[string]string{outputFat: "2023-01-10", outputUneven: "2023-07-10"} {
		body := livBody(30)
		if key == outputUneven {
			body = livUneven()
		}
		livStore(t, s, key, date, body, map[string]string{dicomMetaSubjectID: "S4", dicomMetaContrast: "no"}, phantom.Spleen)
	}
	livStore(t, s, outputLatest, "2024-01-10", livBody(30), map[string]string{dicomMetaSubjectID: "S4", dicomMetaContrast: "no",
		dicomMetaKernel: "B30f", dicomMetaPosition: "HFS"})
	outputStudy(t, s, "2024-01-10", "S4")
	// The mask of the spleen is out of date.
	doc, err := s.loadDocByRef("docs", outputLatest+dicomMasksOf+"liver", dicomDocumentLang)
	if err != nil {
		t.Fatal(err)
	}
	doc.Meta[dicomMetaLabel], doc.Meta[dicomMetaSeriesDigest] = []string{"Spleen"}, []string{"old"}
	delete(doc.Meta, dicomMetaOrgan)
	addTestDoc(t, s, "docs", outputLatest+dicomMasksOf+"spleen", dicomDocumentLang, "A mask.", doc.Meta)
	livStore(t, s, outputEnhanced, "2022-01-10", phantom.Contrasted(), map[string]string{dicomMetaSubjectID: "S5"}, phantom.Spleen)
	return undo
}

// outputStudy stores a study with all that is known about the patient but the sex.
func outputStudy(t *testing.T, s *Server, date, subject string) {
	t.Helper()
	m := dicomMeta{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {subject}, dicomMetaStudyDate: {date}, dicomMetaModality: {"CT"}, dicomMetaBodyPart: {"ABDOMEN"},
		dicomMetaPatientAgeBand: {"50-54"}, dicomMetaPatientWeight: {"70.5"}, dicomMetaPatientHeight: {"1.76"}}
	addTestDoc(t, s, "docs", "dicom/"+date, dicomDocumentLang, "a study", m)
}

// outputPair stores a small mask at two dates, whose change is smaller than its
// error.
var (
	outputPairKeys []any
	outputPairArgs = map[string]any{"collection": cmpCollection, "label": "Body"}
)

func outputPair(t *testing.T, s *Server) func() {
	t.Helper()
	undo := cmpImaging(t, s)
	outputPairKeys = nil
	for i, rows := range []int{4, 6} {
		key := cmpStoredSeries(t, s, cmpSeries{study: 31 + i, series: 1, date: fmt.Sprintf("2024-0%d-10", i+1), soft: 20, meta: map[string][]string{
			dicomMetaBodyPart: {"PART-C"}}})
		s3StoreMask(t, s, cmpCollection, key, "Body", s3FirstRows(rows))
		outputPairKeys = append(outputPairKeys, key)
	}
	outputPairArgs["series"] = outputPairKeys
	return undo
}

func outputOrganCases() map[string][]outputCase {
	of := func(name string, args map[string]any) outputCase {
		args["collection"] = "docs"
		return outputCase{name: name, args: args, prepare: outputOrgans, slow: true}
	}
	similar := map[string]any{"slice": 5, "row": 20, "column": 20}
	return map[string][]outputCase{
		"dicom_review": {
			of("kidney", map[string]any{"key": regLater, "mask": outputKidney, "reference": serKey + dicomMasksOf + "left-kidney"}),
			{name: "many foci", args: map[string]any{"collection": "docs", "key": regLater, "mask": outputKidney}, slow: true,
				prepare: func(t *testing.T, s *Server) func() {
					undo, most := outputOrgans(t, s), dicomStoneMaxFoci
					dicomStoneMaxFoci = 0
					return func() { dicomStoneMaxFoci = most; undo() }
				}},
			of("filled", map[string]any{"key": outputFilled, "mask": outputFilled + dicomMasksOf + "left-kidney"}),
			of("liver", map[string]any{"key": outputLiver, "mask": outputLiverMask,
				"novelty": map[string]any{"referenceCollection": "docs", "similarTo": similar}}),
			of("uneven liver", map[string]any{"key": outputUneven, "mask": outputUneven + dicomMasksOf + "liver"}),
			of("fat liver", map[string]any{"key": outputFat, "mask": outputFat + dicomMasksOf + "liver"}),
			of("enhanced liver", map[string]any{"key": outputEnhanced, "mask": outputEnhanced + dicomMasksOf + "liver"}),
			of("no filter", map[string]any{"key": outputLiver, "mask": outputLiverMask, "reference": outputLiverMask,
				"novelty": map[string]any{"referenceCollection": "docs", "matchDemographics": false}}),
			of("taken for a pancreas", map[string]any{"key": outputEnhanced, "mask": outputEnhanced + dicomMasksOf + "liver", "organ": string(locate.Pancreas)}),
		},
		"dicom_organs": {
			of("some found", map[string]any{"key": outputLiver, "organs": []any{string(locate.Liver), string(locate.LeftLung), string(locate.LeftFemoralHead)}}),
			of("in place of a model", map[string]any{"key": outputLiver, "organs": []any{string(locate.Spleen)}, "prefer": dicomSourceSegmenter}),
		},
		"dicom_segment": {of("organ", map[string]any{"key": outputLiver, "organ": string(locate.Liver)}), of("focus", outputFocus())},
		"dicom_compare": {of("organ", outputCompared("Left kidney")), of("focus", outputCompared("Left kidney focus 1")),
			{name: "within the error", args: outputPairArgs, prepare: outputPair}},
		"dicom_report": {
			of("kidney over time", map[string]any{"study": "dicom/" + revSecond, "deidentify": false, "referenceCollection": "docs"}),
			of("liver", map[string]any{"study": "dicom/91", "deidentify": false, "referenceCollection": "docs"}),
			of("liver over time", map[string]any{"study": "dicom/2024-01-10", "deidentify": false, "referenceCollection": "docs"}),
		},
		"dicom_timeline": {of("organ", map[string]any{"subjectId": "of " + outputLiver}), of("focus", map[string]any{"subjectId": "S1"})},
	}
}

func outputCompared(label string) map[string]any {
	return map[string]any{"series": []any{serKey, regLater}, "label": label}
}

// outputCentre is where the stone lies, known once it is stored.
var outputCentre = map[string]any{}

func outputFocus() map[string]any {
	return map[string]any{"key": serKey, "focus": map[string]any{"mask": serKey + dicomMasksOf + "left-kidney", "centre": outputCentre}}
}

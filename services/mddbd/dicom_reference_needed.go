package main

import (
	"cmp"
	"context"
	"slices"

	"mddb/internal/reference"
	"mddb/internal/storage"
)

// Which published reference values wait for a fact that is not known.

// dicomFactOfReference are the facts about a patient as package reference names
// them. It has others about the scan.
var dicomFactOfReference = map[string]string{
	reference.FactSex: dicomMetaPatientSex, reference.FactAge: dicomFactBirthYear,
	reference.FactHeight: dicomMetaPatientHeight, reference.FactWeight: dicomMetaPatientWeight,
}

// referencesWaiting goes through what was measured in a study: the entries that wait
// for a fact about the patient, by the fact, and the facts that the scan does not
// state.
func (s *Server) referencesWaiting(ctx context.Context, collection string, study *storage.Doc, person *dicomPerson) (map[string][]string, []reference.Need, error) {
	refs, err := s.newReferences(dicomReferenceChoice{}, func() (*dicomPerson, error) { return person, nil })
	if err != nil {
		return nil, nil, err
	}
	ofPatient, ofScan := map[string][]string{}, []reference.Need{}
	ask := func(scan dicomScanFacts, list []reference.Measurement) {
		for _, need := range reference.Needed(list, refs.subject, refs.options(scan)) {
			if !need.OfScan {
				fact := dicomFactOfReference[need.Fact]
				ofPatient[fact] = withNew(ofPatient[fact], need.Entries)
				continue
			}
			at := slices.IndexFunc(ofScan, func(n reference.Need) bool { return n.Fact == need.Fact })
			if at < 0 {
				ofScan = append(ofScan, need)
				continue
			}
			ofScan[at].Entries, ofScan[at].Together = withNew(ofScan[at].Entries, need.Entries), withNew(ofScan[at].Together, need.Together)
		}
	}
	series, err := s.dicomChildDocs(ctx, collection, dicomKindSeries, []storage.Doc{*study})
	if err != nil {
		return nil, nil, cmp.Or(ctx.Err(), errDicomDocumentRead)
	}
	if err := s.askForAnalyses(ctx, collection, study.Key, series, ask); err != nil {
		return nil, nil, err
	}
	masks, err := s.dicomChildDocs(ctx, collection, dicomKindMask, series)
	if err != nil {
		return nil, nil, cmp.Or(ctx.Err(), errDicomDocumentRead)
	}
	for _, mask := range currentOutlines(finishedDicomMasks(masks)) {
		at := slices.IndexFunc(series, func(d storage.Doc) bool { return d.Key == mask.SeriesKey })
		ask(newDicomScanFacts(series[at].Meta), organReferences(dicomOrganOf("", &mask), &mask))
	}
	return ofPatient, ofScan, nil
}

func withNew(list, more []string) []string {
	for _, text := range more {
		list = appendNew(list, text)
	}
	return list
}

func (s *Server) askForAnalyses(ctx context.Context, collection, study string, series []storage.Doc, ask func(dicomScanFacts, []reference.Measurement)) error {
	made := dicomAnalysedStudy{key: study, results: map[string]any{}, from: map[string]string{}}
	if err := s.findResults(ctx, collection, &made, slices.Clone(series)); err != nil {
		return err
	}
	for i := range series {
		for _, kind := range dicomAnalysisKinds {
			if made.from[kind] != series[i].Key {
				continue
			}
			list, contrast, err := s.analysisMeasurements(ctx, collection, series[i].Key, made.results[kind])
			if err != nil {
				return err
			}
			scan := newDicomScanFacts(series[i].Meta)
			if contrast != nil {
				scan.contrast = contrast
			}
			ask(scan, list)
		}
	}
	return nil
}

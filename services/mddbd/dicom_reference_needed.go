package main

import (
	"cmp"
	"context"
	"slices"

	"mddb/internal/locate"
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
	// The patient is known already, which is all that could fail.
	refs, _ := s.newReferences(dicomReferenceChoice{}, func() (*dicomPerson, error) { return person, nil })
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
	outlines := currentOutlines(s.finishedMasks(collection, masks))
	for _, mask := range outlines {
		at := slices.IndexFunc(series, func(d storage.Doc) bool { return d.Key == mask.SeriesKey })
		scan := newDicomScanFacts(series[at].Meta)
		ask(scan, organReferences(dicomOrganOf("", &mask), &mask))
		if isLiver(dicomOrganOf("", &mask)) {
			ask(scan, liverMeasures(outlines, mask.SeriesKey))
		}
	}
	return ofPatient, ofScan, nil
}

// liverMeasures are the densities a review measures in a liver, that against the
// spleen where the scan has one. Which facts they need does not depend on the values.
func liverMeasures(outlines []dicomMaskInfo, series string) []reference.Measurement {
	v := &dicomLiverValues{}
	if slices.ContainsFunc(outlines, func(m dicomMaskInfo) bool {
		return m.SeriesKey == series && dicomOrganOf("", &m) == string(locate.Spleen)
	}) {
		v.LiverMinusSpleenHu = new(0.0)
	}
	return v.references()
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
		one := &series[i]
		for _, kind := range dicomAnalysisKinds {
			if made.from[kind] != one.Key {
				continue
			}
			list, contrast, err := s.analysisMeasurements(ctx, collection, one.Key, made.results[kind])
			if err != nil {
				return err
			}
			scan := newDicomScanFacts(one.Meta)
			if contrast != nil {
				scan.contrast = contrast
			}
			ask(scan, list)
		}
	}
	return nil
}

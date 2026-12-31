package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"mddb/internal/storage"
)

// Which series a comparison is made of. Listed keys are taken as they are.
// For a subject, one series per study is compared:
//
//  1. the one the request names, as baseline or in regions;
//  2. else one that can be measured, and that has a mask with the label when
//     masks are compared and the study has one;
//  3. of several, the one that fewest checks against the baseline series hold
//     back, so that a study contributes the reconstruction that matches;
//  4. then the one with the most slices, then the first key.
//
// The baseline series is picked first, in the study the request names or in
// the earliest study that has a series without defects.

// errDicomComparedRead is errDicomDocumentRead in the words of a comparison.
var errDicomComparedRead = errors.New("a series to compare could not be read")

// Sentences added to the caveats of a result.
const (
	dicomCaveatReference = "A fraction is relative to the voxels of -500 HU and above in the measured part."
	dicomCaveatPicked    = "Where a study has several matching series one is compared: the series named in the request, " +
		"else the one whose technical data are closest to the baseline series, then the one with the most slices. " +
		"List series keys to compare others."
	dicomCaveatPickedMask = "Series that have a mask with this label go before those that have none."
	dicomCaveatRegions    = "Of %d of the %d series only the requested region was measured; " +
		"nothing checks that the regions show the same place."
	dicomCaveatSkipped = "%d of the matching studies %s not listed, because the import is not finished or no pixels are stored."
)

// dicomSelection is what a request compares.
type dicomSelection struct {
	series []*dicomCompared
	// baseline is a series key or a date, empty to leave the choice to
	// package imgcompare.
	baseline string
	caveats  []string
}

// selectDicomSeries finds the series of a request and checks that the
// baseline is one of them.
func (s *Server) selectDicomSeries(ctx context.Context, q *dicomCompareRequest) (*dicomSelection, error) {
	find := s.listedDicomSeries
	if len(q.Series) == 0 {
		find = s.subjectDicomSeries
	}
	selection, err := find(ctx, q)
	if err != nil {
		return nil, err
	}
	if q.Baseline != "" && !slices.ContainsFunc(selection.series, func(c *dicomCompared) bool { return c.isBaseline(q.Baseline) }) {
		return nil, dicomInvalid("baseline names none of the compared series")
	}
	return selection, nil
}

// listedDicomSeries loads the series a request lists by key.
func (s *Server) listedDicomSeries(ctx context.Context, q *dicomCompareRequest) (*dicomSelection, error) {
	selection := &dicomSelection{baseline: q.Baseline}
	for i, key := range q.Series {
		entry := fmt.Sprintf("series[%d]", i)
		doc, err := s.loadDicomSeriesDoc(ctx, q.Collection, key)
		if errors.Is(err, errDicomDocumentRead) {
			return nil, errDicomComparedRead
		}
		if err != nil {
			return nil, dicomEntryError(entry, err)
		}
		if first(doc.Meta[dicomMetaSubjectID]) != subjectOf(selection.series, *doc) {
			return nil, dicomInvalid("%s belongs to another subject than series[0]", entry)
		}
		c := newDicomCompared(*doc, entry)
		if err := c.unusable(); err != nil {
			return nil, err
		}
		selection.series = append(selection.series, c)
	}
	return selection, s.attachMasks(q, selection.series)
}

// subjectOf is the subject of the series listed so far, that of doc when it is
// the first.
func subjectOf(listed []*dicomCompared, doc storage.Doc) string {
	if len(listed) > 0 {
		doc = listed[0].doc
	}
	return first(doc.Meta[dicomMetaSubjectID])
}

// subjectDicomSeries picks one series from every matching study of a subject.
func (s *Server) subjectDicomSeries(ctx context.Context, q *dicomCompareRequest) (*dicomSelection, error) {
	docs, err := s.dicomDocsByMeta(q.Collection, dicomKindSeries, dicomSubjectFilter(q.SubjectID, q.BodyPart, q.Modality))
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, dicomErrorf(http.StatusNotFound, "no series matches subjectId, bodyPart and modality")
	}
	noteDicomSubject(ctx, &docs[0])
	studies := groupDicomStudies(docs)
	if len(studies) > dicomMaxComparedSeries {
		return nil, dicomInvalid("%d studies match and at most %d are compared: list the keys to compare in series",
			len(studies), dicomMaxComparedSeries)
	}
	usable, err := usableDicomStudies(studies, namedDicomSeries(q))
	if err != nil {
		return nil, err
	}
	if err := s.attachMasks(q, slices.Concat(usable...)); err != nil {
		return nil, err
	}
	selection := pickDicomSeries(preferMasked(usable), q.Baseline)
	if len(docs) > len(studies) {
		selection.caveats = append(selection.caveats, dicomCaveatPicked)
		if q.Label != "" {
			selection.caveats = append(selection.caveats, dicomCaveatPickedMask)
		}
	}
	if skipped := len(studies) - len(usable); skipped > 0 {
		verb := "are"
		if skipped == 1 {
			verb = "is"
		}
		selection.caveats = append(selection.caveats, fmt.Sprintf(dicomCaveatSkipped, skipped, verb))
	}
	return selection, nil
}

// groupDicomStudies puts the series of each study together, the studies in
// order of date.
func groupDicomStudies(docs []storage.Doc) [][]*dicomCompared {
	sortByStudyDate(docs)
	var studies [][]*dicomCompared
	position := map[string]int{}
	for _, doc := range docs {
		parent := first(doc.Meta[metaParent])
		i, known := position[parent]
		if !known {
			i = len(studies)
			position[parent] = i
			studies = append(studies, nil)
		}
		studies[i] = append(studies[i], newDicomCompared(doc, "a matching series"))
	}
	return studies
}

// namedDicomSeries are the keys a request names besides the subject.
func namedDicomSeries(q *dicomCompareRequest) []string {
	named := []string{q.Baseline}
	for _, region := range q.Regions {
		named = append(named, region.Key)
	}
	return named
}

// usableDicomStudies keeps the series that can take part. In a study with a
// named series only that one is left, and it is an error when it cannot.
func usableDicomStudies(studies [][]*dicomCompared, named []string) ([][]*dicomCompared, error) {
	var usable [][]*dicomCompared
	for _, study := range studies {
		for _, key := range named {
			if i := slices.IndexFunc(study, func(c *dicomCompared) bool { return c.point.Key == key }); i >= 0 {
				if err := study[i].unusable(); err != nil {
					return nil, err
				}
				study = study[i : i+1]
				break
			}
		}
		study = slices.DeleteFunc(slices.Clone(study), func(c *dicomCompared) bool { return c.unusable() != nil })
		if len(study) > 0 {
			usable = append(usable, study)
		}
	}
	if len(usable) == 0 {
		return nil, dicomErrorf(http.StatusConflict, "no matching series has a finished import with stored pixels")
	}
	return usable, nil
}

// applyRegions gives each named series its region.
func (d *dicomSelection) applyRegions(regions []dicomRegion) error {
	for i := range regions {
		n := slices.IndexFunc(d.series, func(c *dicomCompared) bool { return c.point.Key == regions[i].Key })
		if n < 0 {
			return dicomInvalid("regions[%d] names none of the compared series", i)
		}
		if !d.series[n].hasValues() {
			return dicomInvalid("regions[%d]: the values of this series are not calibrated, so nothing is measured", i)
		}
		d.series[n].region = &regions[i]
		d.series[n].entry = fmt.Sprintf("regions[%d]", i)
	}
	if len(regions) > 0 {
		d.caveats = append(d.caveats, fmt.Sprintf(dicomCaveatRegions, len(regions), len(d.series)))
	}
	return nil
}

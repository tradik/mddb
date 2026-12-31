package main

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"mddb/internal/imgcompare"
	"mddb/internal/storage"
)

// A series as a comparison sees it, and which of a study's series is the best
// one to compare (the rule is in dicom_compare_select.go).

// dicomCompared is a series considered for a comparison.
type dicomCompared struct {
	doc storage.Doc
	// entry names the series in a refusal, which must not hold its key.
	entry string
	point imgcompare.Series
	// region is the part to measure, nil for all of it.
	region *dicomRegion
	// masks are the usable masks with the label asked for, in order of key;
	// the last one is compared.
	masks []dicomMaskInfo
}

func newDicomCompared(doc storage.Doc, entry string) *dicomCompared {
	m := dicomMeta(doc.Meta)
	c := &dicomCompared{doc: doc, entry: entry, point: imgcompare.Series{
		StudyDate: m.text(dicomMetaStudyDate), Key: doc.Key,
		Modality: m.text(dicomMetaModality), BodyPart: m.text(dicomMetaBodyPart), Calibrated: m.flag(dicomMetaCalibrated),
		Kernel: m.joined(dicomMetaKernel), Contrast: imgcompare.Contrast(m.text(dicomMetaContrast)),
		SliceThickness:      derefFloat64(m.number(dicomMetaSliceThickness), 0),
		CoverageMm:          derefFloat64(m.number(dicomMetaCoverageMm), 0),
		GeometryIssues:      m.list(dicomMetaGeometryIssues),
		FrameOfReferenceUID: m.text(dicomMetaFrameOfRef),
	}}
	copy(c.point.PixelSpacing[:], m.numbers(dicomMetaPixelSpacing, 2))
	copy(c.point.Orientation[:], m.numbers(dicomMetaOrientation, 6))
	return c
}

// unusable says why a series cannot take part, nil when it can. A projection
// X-ray needs no pixels: only its technical data are compared.
func (c *dicomCompared) unusable() error {
	m := dicomMeta(c.doc.Meta)
	if !m.imported() {
		return dicomEntryError(c.entry, errDicomUnfinished)
	}
	if !m.flag(dicomMetaHasPixels) && !c.projection() {
		return dicomNoPixels(c.entry)
	}
	return nil
}

// hasValues reports whether the numbers of the series can be compared.
func (c *dicomCompared) hasValues() bool { return dicomHasValues(c.point) }

func (c *dicomCompared) projection() bool {
	return !dicomHasValues(imgcompare.Series{Modality: c.point.Modality, Calibrated: true})
}

// dicomHasValues asks the package that compares, which knows the modalities
// whose values are never calibrated.
func dicomHasValues(series imgcompare.Series) bool {
	return slices.ContainsFunc(imgcompare.Comparable(series, series), func(check imgcompare.Check) bool {
		return check.Code == imgcompare.CheckCalibration && check.Outcome == imgcompare.OutcomePass
	})
}

// dated reports whether the series has a place in time.
func (c *dicomCompared) dated() bool {
	_, err := time.Parse(time.DateOnly, c.point.StudyDate)
	return err == nil
}

// isBaseline reports whether the series is the one a baseline parameter names.
func (c *dicomCompared) isBaseline(wanted string) bool {
	return c.dated() && (c.point.Key == wanted || c.point.StudyDate == wanted)
}

// problems counts the checks against a reference that keep the series out of
// the comparison, and those that only withhold candidates.
func (c *dicomCompared) problems(reference imgcompare.Series) (blocking, suppressing int) {
	for _, check := range imgcompare.Comparable(reference, c.point) {
		switch check.Outcome {
		case imgcompare.OutcomeBlocks:
			blocking++
		case imgcompare.OutcomeSuppresses:
			suppressing++
		}
	}
	return blocking, suppressing
}

func (c *dicomCompared) sliceCount() int {
	return derefInt(dicomMeta(c.doc.Meta).count(dicomMetaSliceCount), 0)
}

// pickDicomSeries picks the baseline series and then, from every study, the
// series that matches it best.
func pickDicomSeries(studies [][]*dicomCompared, wanted string) *dicomSelection {
	baseline := pickDicomBaseline(studies, wanted)
	selection := &dicomSelection{}
	if baseline.dated() {
		selection.baseline = baseline.point.Key
	}
	for _, study := range studies {
		if slices.Contains(study, baseline) {
			selection.series = append(selection.series, baseline)
			continue
		}
		selection.series = append(selection.series, bestDicomSeries(study, &baseline.point))
	}
	return selection
}

// pickDicomBaseline is the best series of the study that wanted names, or of
// the first dated study where it has no defect, or of the first study.
func pickDicomBaseline(studies [][]*dicomCompared, wanted string) *dicomCompared {
	var fallback *dicomCompared
	for _, study := range studies {
		best := bestDicomSeries(study, nil)
		blocking, _ := best.problems(best.point)
		if best.isBaseline(wanted) || wanted == "" && best.dated() && blocking == 0 {
			return best
		}
		if fallback == nil || !fallback.dated() && best.dated() {
			fallback = best
		}
	}
	return fallback
}

// bestDicomSeries is the series that fewest checks hold back, then the one
// with the most slices, then the first key. Without a reference each series
// is checked for its own defects.
func bestDicomSeries(study []*dicomCompared, reference *imgcompare.Series) *dicomCompared {
	return slices.MinFunc(study, func(a, b *dicomCompared) int {
		blocksA, suppressesA := a.problems(*cmp.Or(reference, &a.point))
		blocksB, suppressesB := b.problems(*cmp.Or(reference, &b.point))
		return cmp.Or(
			cmp.Compare(blocksA, blocksB), cmp.Compare(suppressesA, suppressesB),
			cmp.Compare(b.sliceCount(), a.sliceCount()), strings.Compare(a.point.Key, b.point.Key))
	})
}

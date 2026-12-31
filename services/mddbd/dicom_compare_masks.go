package main

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"mddb/internal/imgcompare"
	"mddb/internal/stats"
)

// Comparing masks: with a label, each series takes part with its mask of that
// label, measured inside it. A series without such a mask keeps its place in
// the answer and has no values; nothing is measured in its stead.

const (
	// dicomScalarMean names the mean value inside a mask.
	dicomScalarMean = "meanHu"

	dicomCaveatMaskReference = "A fraction is relative to all voxels of the mask."
	dicomCaveatNoMask        = "Nothing was measured in %s: there is no usable mask with this label. A mask made before the series changed is not used."
	dicomCaveatMasks         = "%s has %d masks with this label; the last one in order of key was measured: %s."
	dicomCaveatMethods       = "The masks were not all made in the same way: the value range or the opening radius differs, " +
		"or some were imported. Where a mask differs in this from the one it is compared with, no candidate is marked."
)

// checkLabel brings a label into the form in which masks store it.
func (q *dicomCompareRequest) checkLabel() error {
	if q.Label == "" {
		return nil
	}
	if len(q.Regions) > 0 {
		return dicomInvalid("give either label or regions: a mask is measured as a whole")
	}
	if q.Label = dicomMaskLabel(q.Label); q.Label == "" {
		return dicomInvalid("label has no printable text")
	}
	return nil
}

// attachMasks finds the masks with the requested label. It does nothing for a
// request without one.
func (s *Server) attachMasks(q *dicomCompareRequest, series []*dicomCompared) error {
	if q.Label == "" {
		return nil
	}
	parents := make([]string, len(series))
	for i, c := range series {
		parents[i] = c.doc.Key
	}
	docs, err := s.dicomDocsByMeta(q.Collection, dicomKindMask, map[string][]string{metaParent: parents})
	if err != nil {
		return errDicomComparedRead
	}
	masksOf := groupByParent(docs)
	for _, c := range series {
		masks := slices.DeleteFunc(s.finishedMasks(q.Collection, masksOf[c.doc.Key]), func(m dicomMaskInfo) bool { return m.Label != q.Label })
		if len(masks) == 0 {
			continue
		}
		pixels, err := s.openVolume(q.Collection, c.doc.ID)
		if err != nil {
			return dicomPixelError(c.entry, err)
		}
		c.masks = slices.DeleteFunc(currentLast(masks), func(m dicomMaskInfo) bool { return m.checkSeries(&pixels.manifest) != nil })
	}
	return nil
}

func (c *dicomCompared) hasMask() bool { return len(c.masks) > 0 }

// mask is the one that is compared.
func (c *dicomCompared) mask() *dicomMaskInfo { return &c.masks[len(c.masks)-1] }

// preferMasked leaves, in every study where some series have a mask, only
// those.
func preferMasked(studies [][]*dicomCompared) [][]*dicomCompared {
	out := make([][]*dicomCompared, len(studies))
	for i, study := range studies {
		out[i] = slices.DeleteFunc(slices.Clone(study), func(c *dicomCompared) bool { return !c.hasMask() })
		if len(out[i]) == 0 {
			out[i] = study
		}
	}
	return out
}

// useMasks notes how the masks were made and picks a baseline that has one:
// the requested one, or the first series without a defect. It refuses a
// comparison with fewer than two masks.
func (d *dicomSelection) useMasks(wanted string) error {
	var masked []*dicomCompared
	for _, c := range d.series {
		if c.hasMask() {
			c.point.MaskMethod = c.mask().howMade()
			masked = append(masked, c)
		}
	}
	if len(masked) < 2 {
		return dicomErrorf(http.StatusConflict,
			"a comparison needs a usable mask with this label in at least 2 series, and %d of the %d series have one", len(masked), len(d.series))
	}
	slices.SortStableFunc(masked, func(a, b *dicomCompared) int {
		return cmp.Or(strings.Compare(a.point.StudyDate, b.point.StudyDate), strings.Compare(a.point.Key, b.point.Key))
	})
	suits := func(c *dicomCompared) bool { return c.isBaseline(wanted) }
	if wanted == "" {
		suits = func(c *dicomCompared) bool {
			blocking, _ := c.problems(c.point)
			return c.dated() && blocking == 0
		}
	}
	if i := slices.IndexFunc(masked, suits); i >= 0 {
		d.baseline = masked[i].point.Key
	} else if wanted != "" {
		return dicomErrorf(http.StatusConflict, "the baseline has no usable mask with this label")
	}
	return nil
}

// howMade is the method with its parameters. Sizes of masks are compared
// without a remark only when it is the same.
func (i *dicomMaskInfo) howMade() string {
	if m := i.model(); m != nil {
		return fmt.Sprintf("outlined by the model %s, version %s", m.ID, m.Version)
	}
	if i.Organ != "" {
		// The method is the same whatever values it found in each scan.
		return "found by the server"
	}
	if g := i.Grown; g != nil {
		return fmt.Sprintf("grown over %d to %d HU, opening radius %d", g.HuMin, g.HuMax, g.OpeningRadius)
	}
	return i.Method
}

// measureDicomMasks fills in the measurements of the series that have a mask.
// One mask is in memory at a time, and only the slices it reaches are read.
func (s *Server) measureDicomMasks(ctx context.Context, collection string, series []*dicomCompared, ranges dicomCountRanges) error {
	var voxels int64
	for _, c := range series {
		if !c.hasValues() {
			continue
		}
		m, err := s.openMeasured(collection, c)
		if err != nil {
			return err
		}
		if !c.hasMask() || !c.hasValues() {
			continue
		}
		mask, err := s.loadDicomMask(ctx, collection, c.mask().Key)
		if err == nil {
			err = mask.fits(&m.reader.manifest)
		}
		if err != nil {
			return dicomEntryError(c.entry, err)
		}
		m.part.mask = mask.Mask
		read := m.part.readSlices()
		voxels += int64(read.End-read.Start) * int64(m.reader.manifest.Rows) * int64(m.reader.manifest.Cols)
		if err := checkComparedVoxels(voxels); err != nil {
			return err
		}
		counted, err := s.countCompared(ctx, m, ranges.ranges)
		if err != nil {
			return err
		}
		c.point.Measurements = ranges.maskMeasurements(counted, mask.used(&m.reader.manifest), derefFloat64(dicomVoxelVolume(&m.reader.manifest), -1))
		c.point.Measurements.Errors = map[string]*stats.Uncertainty{
			imgcompare.KindVolume: mask.Errors.volumeMm3, imgcompare.KindScalar + ":" + dicomScalarMean: mask.Errors.meanHu,
		}
	}
	return nil
}

// maskMeasurements are the values inside a mask: its volume, the mean, and the
// intervals as parts of all its voxels.
func (r dicomCountRanges) maskMeasurements(counted *dicomCounted, mask *dicomUsedMask, voxelMm3 float64) imgcompare.Measurements {
	m := r.measurements(counted.ranges, voxelMm3)
	m.ReferenceVoxels, m.VolumeMm3 = mask.VoxelCount, mask.VolumeMm3
	if counted.voxels > 0 {
		m.Scalars = map[string]float64{dicomScalarMean: counted.sum / float64(counted.voxels)}
	}
	return m
}

// maskCaveats says which points have no mask, which one was used where there
// are several, and whether they were made in different ways. A point is named
// by its place in the answer.
func (d *dicomSelection) maskCaveats(points []imgcompare.Point) []string {
	var without, caveats []string
	methods := map[string]bool{}
	for i, point := range points {
		entry := fmt.Sprintf("points[%d]", i)
		at := slices.IndexFunc(d.series, func(c *dicomCompared) bool { return c.point.Key == point.SeriesKey })
		c := d.series[at]
		if !c.hasMask() {
			without = append(without, entry)
			continue
		}
		methods[strings.ToLower(c.point.MaskMethod)] = true
		if n := len(c.masks); n > 1 {
			caveats = append(caveats, fmt.Sprintf(dicomCaveatMasks, entry, n, c.mask().Key[strings.LastIndex(c.mask().Key, "/")+1:]))
		}
	}
	if len(without) > 0 {
		caveats = append(caveats, fmt.Sprintf(dicomCaveatNoMask, strings.Join(without, ", ")))
	}
	if len(methods) > 1 {
		caveats = append(caveats, dicomCaveatMethods)
	}
	return caveats
}

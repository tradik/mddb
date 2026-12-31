package main

import (
	"cmp"
	"context"
	"slices"

	"mddb/internal/dicom"
	"mddb/internal/segment"
	"mddb/internal/volume"
)

// The part of a series that a measurement or a comparison reads.

// dicomMaxSelectedValues bounds the values of all slices one request selects:
// 1 GiB as stored, the default limit of a whole series.
const dicomMaxSelectedValues = 512 << 20

// dicomSeriesPart is a part of a series, always in full.
type dicomSeriesPart struct {
	slices, rows, columns dicomRange
	// mask leaves only its voxels of that part; nil leaves all.
	mask *segment.Mask
}

// readSlices are the slices that have to be read: all of the part, or those
// between the first and the last with voxels of the mask.
func (p *dicomSeriesPart) readSlices() dicomRange {
	if p.mask == nil {
		return p.slices
	}
	bounds, _ := p.mask.Bounds()
	start := max(p.slices.Start, bounds.Slices.Start)
	return dicomRange{Start: start, End: max(start, min(p.slices.End, bounds.Slices.End))}
}

// runs are the pixels the part takes of a slice, row by row.
func (p *dicomSeriesPart) runs(index int) []segment.Run {
	var runs []segment.Run
	if p.mask == nil {
		for row := p.rows.Start; row < p.rows.End; row++ {
			runs = append(runs, segment.Run{Row: row, Start: p.columns.Start, End: p.columns.End})
		}
		return runs
	}
	for _, run := range p.mask.Slice(index) {
		run.Start, run.End = max(run.Start, p.columns.Start), min(run.End, p.columns.End)
		if run.Row >= p.rows.Start && run.Row < p.rows.End && run.Start < run.End {
			runs = append(runs, run)
		}
	}
	return runs
}

// newDicomSeriesPart checks the selected slices and box against the stored
// size; nil selects all.
func newDicomSeriesPart(m *volume.Manifest, selected *dicomRange, box *dicomBox) (dicomSeriesPart, error) {
	if box == nil {
		box = &dicomBox{}
	}
	slices, slicesErr := selected.within("slices", len(m.Slices))
	rows, rowsErr := box.Rows.within("box.rows", m.Rows)
	columns, columnsErr := box.Columns.within("box.columns", m.Cols)
	return dicomSeriesPart{slices: slices, rows: rows, columns: columns}, cmp.Or(slicesErr, rowsErr, columnsErr)
}

// within checks a selected range against the real size; nil selects all.
func (r *dicomRange) within(name string, size int) (dicomRange, error) {
	if r == nil {
		return dicomRange{End: size}, nil
	}
	return *r, r.check(name, size)
}

// checkWork refuses a selection of more slices than one request may read.
// Slices are read whole, so a smaller box does not help.
func (d *dicomSeries) checkWork(selected dicomRange) error {
	if most := dicomMaxSelectedValues / d.sliceValues(); int64(selected.End-selected.Start) > most {
		return dicomInvalid("one request reads at most %d slices of this size: select fewer", most)
	}
	return nil
}

// summarizePart adds the values of a part to summarizer, one slice in memory
// at a time, and returns the summary.
func (d *dicomSeries) summarizePart(ctx context.Context, summarizer *dicom.Summarizer, part dicomSeriesPart) (dicom.Summary, error) {
	read := part.readSlices()
	for index := read.Start; index < read.End; index++ {
		if err := ctx.Err(); err != nil {
			return dicom.Summary{}, err
		}
		in, err := d.partInstance(index, &part)
		if err == nil && in != nil {
			err = summarizer.Add(in, 0)
		}
		if err != nil {
			return dicom.Summary{}, err
		}
	}
	return summarizer.Summary(), nil
}

// partInstance is what a part takes of a slice, nil when that is nothing.
func (d *dicomSeries) partInstance(index int, part *dicomSeriesPart) (*dicom.Instance, error) {
	if part.mask == nil {
		return d.instance(index, part.rows, part.columns)
	}
	runs := part.runs(index)
	if len(runs) == 0 {
		return nil, nil
	}
	return d.maskedInstance(index, runs)
}

// dicomVoxelVolume is the volume of one voxel in mm³, nil when it is not known:
// the spacing does not hold in the patient, there is no distance between
// slices, or slices share a place, so that counting them counts the same space
// twice.
func dicomVoxelVolume(m *volume.Manifest) *float64 {
	if m.PixelSpacing == nil || !m.PixelSpacing.Anatomical || m.SliceSpacing <= 0 ||
		slices.Contains(m.GeometryIssues, volume.IssueDuplicatePosition) {
		return nil
	}
	return new(m.PixelSpacing.Row * m.PixelSpacing.Col * m.SliceSpacing)
}

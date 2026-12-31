package segment

import (
	"context"
	"math/bits"
)

// measure counts the voxels of a mask that is not empty, those on its surface
// and those on the border of the box, which holds all of the mask. It counts
// in the words of the mask and keeps nothing.
func (r *Report) measure(ctx context.Context, m *Mask, box Box) error {
	for slice, p := range m.planes {
		if err := ctx.Err(); err != nil {
			return err
		}
		below, above := m.at(slice-1), m.at(slice+1)
		for i, word := range p {
			r.Voxels += int64(bits.OnesCount64(word))
			r.SurfaceVoxels += int64(bits.OnesCount64(word &^ m.interior(below, p, above, i)))
		}
		r.BorderVoxels += m.countBorder(p, slice, box)
	}
	r.BorderFraction = float64(r.BorderVoxels) / float64(r.SurfaceVoxels)
	return nil
}

// countBorder counts the voxels of one slice that lie on the border of the box.
func (l layout) countBorder(p plane, slice int, box Box) int64 {
	if p == nil || box.Slices.isEdge(slice) {
		return p.count()
	}
	var total int64
	for row := range l.rows {
		if box.Rows.isEdge(row) {
			total += plane(l.row(p, row)).count()
			continue
		}
		if l.isSet(p, row, box.Columns.Start) {
			total++
		}
		if last := box.Columns.End - 1; last > box.Columns.Start && l.isSet(p, row, last) {
			total++
		}
	}
	return total
}

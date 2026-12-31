package segment

import (
	"context"
	"math/bits"
)

// growOpened grows from the seeds in the morphological opening of whole. The
// growth itself runs in the eroded set, so it never passes a bridge that
// opening cuts, however large the tissue behind it is.
func growOpened(ctx context.Context, dims Dims, whole *planeSet, opts Options, report *Report) (*Mask, error) {
	core := whole
	for range opts.OpeningRadius {
		core = eroded(core, dims.layout())
	}
	if err := checkSeeds(ctx, core, dims.layout(), opts.Seeds, ErrSeedRemoved); err != nil {
		return nil, err
	}
	region := newFlood(core, dims, opts.MaxVoxels, opts.MaxWork)
	for _, seed := range opts.Seeds {
		if _, err := region.add(ctx, seed); err != nil {
			return nil, err
		}
	}
	report.WorkLimitReached = region.exhausted
	mask := region.mask
	for range opts.OpeningRadius {
		var err error
		if mask, err = mask.dilated(ctx); err != nil {
			return nil, err
		}
	}
	return mask, nil
}

// dilated returns the mask grown by one voxel. After as many erosions as
// dilations the result lies within the set that was eroded: all neighbours of
// an eroded voxel were in it. So it stays inside the volume, box and range
// without a check.
func (m *Mask) dilated(ctx context.Context) (*Mask, error) {
	out := newMask(m.dims)
	for slice := range m.planes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out.planes[slice] = m.dilate(m.at(slice-1), m.at(slice), m.at(slice+1))
	}
	return out, nil
}

// countRemoved counts the pieces of whole that touch the mask but were cut off
// it.
func (r *Report) countRemoved(ctx context.Context, whole *planeSet, mask *Mask, opts Options) error {
	rest := remainder(whole, mask)
	pieces := newFlood(rest, mask.dims, opts.MaxVoxels, opts.MaxWork)
	contact := mask.newPlane()
	for slice := range mask.planes {
		below, here, above := mask.at(slice-1), mask.at(slice), mask.at(slice+1)
		if below == nil && here == nil && above == nil {
			continue
		}
		mask.dilateInto(contact, below, here, above)
		p, err := rest.plane(ctx, slice)
		if err != nil {
			return err
		}
		// Bits that dilation set beyond the last column are not in p.
		for i := range p {
			if err := r.countTouched(ctx, pieces, slice, i, contact[i]&p[i]); err != nil {
				return err
			}
			if r.RemovedLimited {
				return nil
			}
		}
	}
	return nil
}

// countTouched counts the pieces with voxels among touched, in the word at i of
// a slice, that were not counted before.
func (r *Report) countTouched(ctx context.Context, pieces *flood, slice, i int, touched uint64) error {
	for touched != 0 && !r.RemovedLimited {
		row, column := i/pieces.mask.words, i%pieces.mask.words*wordBits+bits.TrailingZeros64(touched)
		isNew, err := pieces.add(ctx, Voxel{slice, row, column})
		if err != nil {
			return err
		}
		if isNew {
			r.RemovedComponents++
		}
		r.RemovedVoxels, r.RemovedLimited = pieces.voxels, pieces.isStopped()
		// add has put at least this voxel into the plane.
		touched &^= pieces.mask.planes[slice][i]
	}
	return nil
}

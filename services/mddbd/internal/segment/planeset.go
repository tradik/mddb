package segment

import "context"

// planeSet is a set of voxels whose slices are worked out when they are first
// asked for, and then kept.
type planeSet struct {
	planes []plane
	known  []bool
	build  func(ctx context.Context, slice int) (plane, error)
}

func newPlaneSet(slices int, build func(context.Context, int) (plane, error)) *planeSet {
	return &planeSet{planes: make([]plane, slices), known: make([]bool, slices), build: build}
}

// plane returns one slice; outside the volume it is empty.
func (s *planeSet) plane(ctx context.Context, slice int) (plane, error) {
	if slice < 0 || slice >= len(s.planes) {
		return nil, nil
	}
	if !s.known[slice] {
		built, err := s.build(ctx, slice)
		if err != nil {
			return nil, err
		}
		s.planes[slice], s.known[slice] = built, true
	}
	return s.planes[slice], nil
}

// candidates is the set of voxels in the box whose value is in the range.
type candidates struct {
	layout
	reader  SliceReader
	box     Box
	values  valueRange
	padding *int16
	// within has the voxels that may be in the set; nil lets all in.
	within *Mask
	raw    []int16
	// paddingExcluded is true once a voxel was left out only because it holds
	// the padding value.
	paddingExcluded bool
}

func (c *candidates) build(ctx context.Context, slice int) (plane, error) {
	if !c.box.Slices.contains(slice) || c.within != nil && c.within.planes[slice] == nil {
		return nil, nil
	}
	if err := readSlice(ctx, c.reader, slice, c.raw); err != nil {
		return nil, err
	}
	excludesPadding := c.padding != nil && c.values.contains(*c.padding)
	out := c.newPlane()
	for row := c.box.Rows.Start; row < c.box.Rows.End; row++ {
		start := row * c.columns
		for i, value := range c.raw[start+c.box.Columns.Start : start+c.box.Columns.End] {
			if !c.values.contains(value) {
				continue
			}
			if excludesPadding && value == *c.padding {
				c.paddingExcluded = true
				continue
			}
			c.set(out, row, c.box.Columns.Start+i)
		}
	}
	if c.within != nil {
		out.keep(c.within.planes[slice])
	}
	return out.orNil(), nil
}

// eroded returns the set of voxels of whole whose neighbours are all in whole.
func eroded(whole *planeSet, l layout) *planeSet {
	return newPlaneSet(len(whole.planes), func(ctx context.Context, slice int) (plane, error) {
		var around [3]plane
		for i := range around {
			var err error
			if around[i], err = whole.plane(ctx, slice+i-1); err != nil {
				return nil, err
			}
		}
		return l.erode(around[0], around[1], around[2]), nil
	})
}

// remainder returns the voxels of whole that are not in taken.
func remainder(whole *planeSet, taken *Mask) *planeSet {
	return newPlaneSet(len(whole.planes), func(ctx context.Context, slice int) (plane, error) {
		p, err := whole.plane(ctx, slice)
		return p.without(taken.planes[slice]), err
	})
}

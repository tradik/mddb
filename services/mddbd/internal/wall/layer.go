package wall

import (
	"context"
	"slices"
)

const (
	// edgeReach is how far from the expected course in mm the outer side of the
	// layer is looked for.
	edgeReach = 9
	// solidMm is the least thickness of what counts as its outer side.
	solidMm = 3
	// edgeAcross and edgeAlong are how far the surroundings of an edge reach, in
	// rays and mm, and edgeOff how far from them in mm it may lie.
	edgeAcross, edgeAlong, edgeOff = 32, 16, 2.5
)

// findEdge places the outer side of the layer on the sheet.
func (s *sheet) findEdge(ctx context.Context, t tones) error {
	own := make([]float64, len(s.edge))
	found := make([]bool, len(s.edge))
	mid := t.at(0.5)
	nz := s.grid.NZ
	if err := s.parallel(ctx, nz, func(z int) {
		for x := range across {
			own[s.at(x, z)], found[s.at(x, z)] = s.crossing(x, z, mid)
		}
	}); err != nil {
		return err
	}
	return s.parallel(ctx, nz, func(z int) { s.edgeRow(z, own, found) })
}

// edgeRow places the edge in one row from the crossings found around each place.
func (s *sheet) edgeRow(z int, own []float64, found []bool) {
	var near []float64
	for x := range across {
		near = s.edgesAround(near[:0], x, z, own, found)
		if len(near) == 0 {
			continue
		}
		slices.Sort(near)
		i, middle := s.at(x, z), near[len(near)/2]
		s.edge[i] = middle
		if found[i] && own[i] > middle-edgeOff && own[i] < middle+edgeOff {
			s.edge[i], s.seen[i] = own[i], true
		}
	}
	row := s.at(0, z)
	drawnBetween(s.edge[row:row+across], s.seen[row:row+across], false)
}

// edgesAround adds the crossings found in the surroundings of a place.
func (s *sheet) edgesAround(near []float64, x, z int, own []float64, found []bool) []float64 {
	rows := int(edgeAlong / s.grid.Size[2])
	for row := max(0, z-rows); row <= min(s.grid.NZ-1, z+rows); row += 2 {
		for col := max(0, x-edgeAcross); col <= min(across-1, x+edgeAcross); col += 4 {
			if i := s.at(col, row); found[i] {
				near = append(near, own[i])
			}
		}
	}
	return near
}

// crossing is where the value rises to that of muscle, coming from the outside,
// and stays there for solidMm. Without fat outside there is no such place.
func (s *sheet) crossing(x, z int, mid float64) (float64, bool) {
	value := func(depth int) float64 { return float64(s.hu[s.cell(x, depth, z)]) }
	from := min(edgeReach, s.grid.NY-inwards-2)
	for depth := from; depth >= -edgeReach; depth-- {
		outer, inner := value(depth+1), value(depth)
		if inner < mid || outer >= mid || outer < gasHu {
			continue
		}
		solid := true
		for deeper := 1; deeper < solidMm; deeper++ {
			solid = solid && value(depth-deeper) >= mid
		}
		if solid {
			return float64(depth) + (inner-mid)/(inner-outer), true
		}
	}
	return 0, false
}

const (
	// barrierIn and barrierOut enclose, from the outer side of the layer, the
	// depths in which something must close the wall.
	barrierIn, barrierOut = 13, 6
	// mostThick is the most the wall is thick in mm.
	mostThick = 26
	// splitMm is the thickness up to which fat between two muscles does not end
	// the wall.
	splitMm = 3
)

// barrier is the highest value a ray meets on its way through the wall.
func (s *sheet) barrier(x, z int) float64 {
	edge := int(s.edge[s.at(x, z)])
	best := int16(-1024)
	for depth := edge - barrierIn; depth <= min(edge+barrierOut, s.grid.NY-inwards-1); depth++ {
		best = max(best, s.hu[s.cell(x, depth, z)])
	}
	return float64(best)
}

// thickness is that of the wall, 0 where its outer side does not show and
// mostThick where something lies against its inner side.
func (s *sheet) thickness(x, z int, layerHu float64) float64 {
	i := s.at(x, z)
	edge := int(s.edge[i])
	fat, solid := 0, 0
	for depth := edge + 1; depth >= max(edge-mostThick, -inwards); depth-- {
		if float64(s.hu[s.cell(x, depth, z)]) >= layerHu {
			solid, fat = edge+1-depth, 0
			continue
		}
		if fat++; solid > 0 && fat > splitMm || edge-depth > barrierIn && solid == 0 {
			return float64(solid)
		}
	}
	return mostThick
}

package wall

import (
	"math"
	"slices"
)

const (
	// aroundMm and alongMm are how far to each side, and to the head and the feet,
	// the surroundings of a place reach. Half of them may be a gap or a bulge.
	aroundMm, alongMm = 85, 30
	// bulge is how far outside the smooth course a radius is no part of the layer
	// but something on it, or the skin.
	bulge = 14
	// every is the distance in rays of the samples of the surroundings.
	every = 6
)

// steady is the median of the smooth courses of the planes around one, so that a
// plane whose own course went wrong does not count.
func (b *baseline) steady(own []circle, z int) (out circle) {
	planes := int(math.Round(alongMm / 2 / b.Grid.Size[2]))
	var values []float64
	for ray := range rays {
		values = values[:0]
		for near := max(0, z-planes); near <= min(len(own)-1, z+planes); near++ {
			if b.valid[near] {
				values = append(values, own[near][ray])
			}
		}
		slices.Sort(values)
		out[ray] = values[len(values)/2]
	}
	return out
}

// surroundings is the median of what is left after the smooth course.
func (b *baseline) surroundings(rest []circle, z int) circle {
	planes := int(math.Ceil(alongMm / b.Grid.Size[2]))
	var out circle
	var values []float64
	for at := 0; at < rays; at += every {
		reach := int(aroundMm / (max(40, b.outer[z][at]) * 2 * math.Pi / rays))
		values = values[:0]
		for near := max(0, z-planes); near <= min(len(rest)-1, z+planes); near++ {
			if b.valid[near] {
				values = appendRest(values, &rest[near], at, reach)
			}
		}
		if len(values) > 0 {
			slices.Sort(values)
			out[at] = values[len(values)/2]
		}
	}
	for ray := range rays {
		low := ray / every * every
		part := float64(ray-low) / every
		out[ray] = out[low] + part*(out[(low+every)%rays]-out[low])
	}
	return out
}

// appendRest adds what is left within reach rays of a ray in one plane, without
// hollows and bulges.
func appendRest(values []float64, rest *circle, at, reach int) []float64 {
	for off := -reach; off <= reach; off += every {
		ray := (at + off + 2*rays) % rays
		if v := rest[ray]; v > -hollow(ray) && v < bulge {
			values = append(values, v)
		}
	}
	return values
}

// flankMm is how far beside a bulge or a gap its own flanks may reach.
const flankMm = 14

// bridged keeps the values close to the usual ones and draws the others between
// their neighbours. What lies beside a value far off may be the flank of the same
// bulge, so it is left out as well.
func (b *baseline) bridged(rest, usual []circle, z int) circle {
	planes := int(math.Round(flankMm / b.Grid.Size[2]))
	var seen [rays]bool
	for ray := range seen {
		seen[ray] = true
	}
	for near := max(0, z-planes); near <= min(len(rest)-1, z+planes); near++ {
		if !b.valid[near] {
			continue
		}
		for ray := range rays {
			if off := rest[near][ray] - usual[near][ray]; off >= -nearInside && off <= nearOutside {
				continue
			}
			reach := int(flankMm / (max(40, b.outer[z][ray]) * 2 * math.Pi / rays))
			for off := -reach; off <= reach; off++ {
				seen[(ray+off+rays)%rays] = false
			}
		}
	}
	out := rest[z]
	if !drawnBetween(out[:], seen[:], true) {
		return usual[z]
	}
	return out
}

// drawnBetween replaces the values not seen by a line between the seen ones
// beside them. It reports whether there was any.
func drawnBetween(values []float64, seen []bool, closed bool) bool {
	n := len(values)
	first := slices.Index(seen, true)
	if first < 0 {
		return false
	}
	last := first
	for off := 1; off <= n; off++ {
		i := (first + off) % n
		if !seen[i] {
			continue
		}
		gap := (i - last + n) % n
		if gap == 0 {
			gap = n
		}
		for k := 1; k < gap; k++ {
			part := float64(k) / float64(gap)
			at := (last + k) % n
			switch {
			case closed || last+gap < n:
				values[at] = values[last] + part*(values[i]-values[last])
			case last+k < n: // behind the last one of an open line
				values[at] = values[last]
			default: // before the first one
				values[at] = values[i]
			}
		}
		last = i
	}
	return true
}

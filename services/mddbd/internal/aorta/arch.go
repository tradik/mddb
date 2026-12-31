package aorta

import (
	"math"
	"slices"

	"mddb/internal/segment"
)

const (
	// archMm is the longest line that is followed beyond the part running down
	// beside the column: over the arch and down to the heart.
	archMm = 260
	// archLook is how much of the scan has to lie above that part, and how much
	// of its upper end is taken once more, since cross-sections across the
	// patient cut an arch at a slant.
	archLook, archAgain = 15, 15
	archBack            = 6 // cross-sections a direction is taken from
	archLost            = 3 // cross-sections in a row without a clear edge
	archClear           = 0.45
	archChange          = 1.35 // how many times wider or narrower the next may be
)

// archBox adds the place of an arch above the end of a line to a box.
func archBox(b *bounds, a *affine, top vec, highest float64) {
	b.add(a.voxel(top.plus(vec{-90, -130, 0})))
	b.add(a.voxel(top.plus(vec{40, 30, min(highest-top[2], archMm/2)})))
}

// highest is z of the upper end of the scan.
func (a *affine) highest(dims segment.Dims) float64 {
	top := math.Inf(-1)
	for corner := range 8 {
		p := a.place(float64(corner&1*(dims.Slices-1)), float64(corner>>1&1*(dims.Rows-1)), float64(corner>>2*(dims.Columns-1)))
		top = max(top, p[2])
	}
	return top
}

// upstream follows the vessel from the upper end of a line against the blood,
// from cross-section to cross-section, and gives the longer line.
func (f *field) upstream(line []node, soft float64) []node {
	again := min(int(archAgain/sectionMm), len(line))
	rest := line[again:]
	if len(rest) <= archBack {
		return line
	}
	v := vessel{soft: soft, contrast: f.contrastIn(frames(rest), soft)}
	// The newest node is the last one here.
	walked := append([]node(nil), rest[:archBack+1]...)
	slices.Reverse(walked)
	at, lost := upright, 0
	for step := 0; step < archMm/sectionMm && lost < archLost; step++ {
		last := walked[len(walked)-1]
		along := last.at.minus(walked[len(walked)-1-archBack].at).unit()
		at = at.turned(last.at.plus(along.times(sectionMm)), along.times(-1))
		radii := make([]float64, 0, archBack)
		for _, n := range walked[len(walked)-archBack:] {
			radii = append(radii, n.prior)
		}
		usual := median(radii)
		s := v.outlineOf(f, at, node{prior: usual, trusted: true})
		r := s.shape.equivalent() / 2
		if !s.whole || r > archChange*usual || r < usual/archChange {
			break
		}
		if lost++; s.clear() >= archClear {
			lost = 0
		}
		// A side branch or a slant must not pull the line away at once.
		x, y := clamped(s.shape.x, -sectionMm, sectionMm), clamped(s.shape.y, -sectionMm, sectionMm)
		walked = append(walked, node{at: s.place(x, y, 0), prior: r, trusted: true})
	}
	walked = walked[archBack+1 : len(walked)-lost]
	if len(walked) <= again/2 {
		return line // nothing beyond what was known
	}
	slices.Reverse(walked)
	return append(walked, rest...)
}

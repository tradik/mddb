package j2k

import (
	"cmp"
	"slices"
)

// Progression orders (table A.16).
const (
	progressionLRCP = iota
	progressionRLCP
	progressionRPCL
	progressionPCRL
	progressionCPRL
)

// eachPacket visits the packets in the order the codestream has them (Annex
// B.12). With a single component the last two orders are the same.
func (d *tileDecoder) eachPacket(visit func(resolution, precinct, layer int) error) error {
	layers := d.coding.layers
	switch d.coding.progression {
	case progressionLRCP:
		for l := range layers {
			for r := range d.resolutions {
				if err := d.eachPrecinct(r, func(p int) error { return visit(r, p, l) }); err != nil {
					return err
				}
			}
		}
		return nil
	case progressionRLCP:
		for r := range d.resolutions {
			for l := range layers {
				if err := d.eachPrecinct(r, func(p int) error { return visit(r, p, l) }); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, at := range d.positions(d.coding.progression == progressionRPCL) {
		for l := range layers {
			if err := visit(at.resolution, at.precinct, l); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *tileDecoder) eachPrecinct(r int, visit func(p int) error) error {
	for p := range d.resolutions[r].precincts {
		if err := visit(p); err != nil {
			return err
		}
	}
	return nil
}

// position is where a precinct starts on the reference grid.
type position struct{ x, y, resolution, precinct int }

// positions lists all precincts by resolution, and by position in each; or by
// position over all resolutions.
func (d *tileDecoder) positions(byResolution bool) []position {
	var all []position
	for r := range d.resolutions {
		res := &d.resolutions[r]
		shift := d.coding.levels - r
		for p := range res.precincts {
			// The first precincts may start before the tile.
			all = append(all, position{
				x:          max(d.area.x0, (res.firstX+p%res.columns)<<(res.expX+shift)),
				y:          max(d.area.y0, (res.firstY+p/res.columns)<<(res.expY+shift)),
				resolution: r, precinct: p,
			})
		}
	}
	if !byResolution {
		slices.SortStableFunc(all, func(a, b position) int {
			return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x))
		})
	}
	return all
}

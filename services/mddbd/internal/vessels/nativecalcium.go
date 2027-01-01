package vessels

import (
	"context"
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

const (
	// originsMm is how far from the wall of the aorta its branches are looked for.
	originsMm = 22.0
	// The way of an iliac artery is known this far below the bifurcation, and this
	// wide: its own radius and more the farther it is from where it was measured.
	iliacWayMm, iliacWiden = 60.0, 0.12
	// spotLargest is the largest deposit in mm³; more is bone or bowel.
	spotLargest = 900
	// Bone and gas this near to a spot make it part of bone or of bowel.
	boneNearMm, gasNearMm = 4.0, 6.0
	// Noise reaches the threshold in a few voxels of every scan: a deposit has to be
	// this much denser at its densest and this large. Where no vessel is known to
	// run there are cartilage and the content of bowel as well.
	courseAbove, elsewhereAbove, standsMm3 = 40.0, 100.0, 4.0
	gasHu                                  = -300
	// softPart: right beside calcium in a vessel there is its wall and blood,
	// so that a part of what lies around it has the density of soft tissue.
	softPart = 0.3
)

// nativeCalcium looks for calcium in a scan without contrast agent: beside the
// aorta where its branches begin, and along the iliac arteries.
func (w *work) nativeCalcium(ctx context.Context, v *Vessels) error {
	from := w.calciumFrom(w.soft)
	v.Calcium.ThresholdHu = measured.Rounded(from, 0)
	step := max(20, w.noise)
	found, err := w.nativeGrains(ctx, from-step)
	if err != nil {
		return err
	}
	var sum deposit
	voxel := w.geometry.VoxelVolume()
	for _, spot := range spotsOf(found, from, voxel) {
		region := spot[0].region
		volume := float64(len(spot)) * voxel
		if !w.isCalcium(spot, from, volume) {
			continue
		}
		v.addSpot(w, spot, region, region != RegionElsewhere)
		if region == RegionElsewhere {
			continue
		}
		sum.volume += volume
		sum.addDense(spot, from+step, voxel)
	}
	for _, g := range found {
		if g.region != RegionElsewhere && g.value >= from+2*w.noise-step {
			sum.most += voxel
		}
	}
	sum.most = min(sum.most, 2*sum.volume)
	v.Calcium.VolumeMm3 = sum.value()
	return nil
}

// nativeGrains are the voxels from a density on that lie in no bone, aorta or
// kidney.
func (w *work) nativeGrains(ctx context.Context, least float64) ([]grain, error) {
	box := w.field.Part.Box
	bone := w.obstacles(w.soft, w.soft+60, w.trunkSet) // whatever is large and dense
	near := w.lattice.Near(w.nativeBone(bone), boneNearMm)
	found := make([][]grain, box.Slices.End-box.Slices.Start)
	err := parallel(ctx, len(found), func(k int) {
		slice := box.Slices.Start + k
		for row := box.Rows.Start; row < box.Rows.End; row++ {
			for column := box.Columns.Start; column < box.Columns.End; column++ {
				hu := float64(w.field.Part.At(slice, row, column))
				if hu < least || hu >= metalHu {
					continue
				}
				p := w.geometry.Place(float64(slice), float64(row), float64(column))
				if cell := w.lattice.at(p); cell >= 0 && !near[cell] && !w.trunkSet[cell] && !w.inKidney(cell) {
					found[k] = append(found[k], grain{segment.Voxel{Slice: slice, Row: row, Column: column}, 0, hu, 0, w.regionOf(p)})
				}
			}
		}
	})
	return slices.Concat(found...), err
}

// addDense adds the grains of a spot from a density on to the least volume.
func (d *deposit) addDense(spot []grain, from, voxel float64) {
	for _, g := range spot {
		if g.value >= from {
			d.least += voxel
		}
	}
}

// isCalcium reports whether a spot is dense and small enough and lies in soft
// tissue.
func (w *work) isCalcium(spot []grain, from, volume float64) bool {
	above := max(courseAbove, 2*w.noise)
	if spot[0].region == RegionElsewhere {
		above = elsewhereAbove
	}
	return stands(spot, from+above, volume) && volume <= spotLargest && w.inSoftTissue(spot)
}

// inKidney reports whether a cell lies in the mask of a kidney. What is dense there
// is seldom a vessel.
func (w *work) inKidney(cell int) bool {
	return w.leftKidney != nil && w.leftKidney[cell] || w.rightKidney != nil && w.rightKidney[cell]
}

// nativeBone are the cells of bone and of other large dense things.
func (w *work) nativeBone(kinds []uint8) []bool {
	set := make([]bool, len(kinds))
	for i, k := range kinds {
		set[i] = k != free && float64(w.lattice.values[i]) > w.soft+60
	}
	return set
}

// regionOf names the course a place lies on.
func (w *work) regionOf(p Vec) string {
	end := w.descent[len(w.descent)-1]
	if p[2] >= end[2] {
		a := w.aortaAt(p[2])
		away, r := math.Hypot(p[0]-a[0], p[1]-a[1]), w.aortaRadius()
		// Behind the aorta there is the spine.
		if away <= r+originsMm && p[1] < a[1]+0.5*r {
			return RegionOrigins
		}
		return RegionElsewhere
	}
	b := w.aorta.Bifurcation
	if b == nil {
		return RegionElsewhere
	}
	for _, leg := range []struct {
		region string
		iliac  *Vec
		radius float64
	}{{RegionLeftIliac, iliacAt(b.LeftIliac), iliacRadius(b.LeftIliac)}, {RegionRightIliac, iliacAt(b.RightIliac), iliacRadius(b.RightIliac)}} {
		if leg.iliac == nil {
			continue
		}
		down := b.Centre.Mm[2] - p[2]
		if down > iliacWayMm {
			continue
		}
		at := between(b.Centre.Mm, *leg.iliac, down/max(b.Centre.Mm[2]-leg.iliac[2], 5))
		if math.Hypot(p[0]-at[0], p[1]-at[1]) <= leg.radius+3+iliacWiden*down {
			return leg.region
		}
	}
	return RegionElsewhere
}

// stands reports whether a spot is dense and large enough to be no noise.
func stands(spot []grain, least, volume float64) bool {
	peak := 0.0
	for _, g := range spot {
		peak = max(peak, g.value)
	}
	return peak >= least && volume >= standsMm3
}

// inSoftTissue reports whether a spot lies in or at soft tissue and away from
// gas, as the wall of a vessel does. In bowel there is gas nearby.
func (w *work) inSoftTissue(spot []grain) bool {
	l := w.lattice
	soft, all, gas := 0, 0, false
	for _, g := range spot[:min(len(spot), 40)] {
		p := w.geometry.Place(float64(g.voxel.Slice), float64(g.voxel.Row), float64(g.voxel.Column))
		l.ball(p, gasNearMm, func(i int, d2 float64) {
			v := float64(l.values[i])
			gas = gas || v < gasHu
			if d2 <= 9 {
				all++
				if v > w.soft-60 {
					soft++
				}
			}
		})
	}
	return !gas && float64(soft) >= softPart*float64(all)
}

// aortaRadius is the usual radius of the aorta.
func (w *work) aortaRadius() float64 {
	var values []float64
	for i := range w.aorta.Stations {
		values = append(values, w.aorta.Stations[i].EquivalentMm/2)
	}
	return quantile(values, 0.5)
}

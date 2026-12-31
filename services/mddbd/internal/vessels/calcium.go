package vessels

import (
	"cmp"
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

// The regions of calcium in a scan without a tree.
const (
	// RegionOrigins is where branches leave the front and the sides of the aorta.
	RegionOrigins = "aorticBranchOrigins"
	// RegionLeftIliac and RegionRightIliac are the ways of the iliac arteries.
	RegionLeftIliac  = "leftIliacCourse"
	RegionRightIliac = "rightIliacCourse"
	// RegionElsewhere: no vessel is known to run there.
	RegionElsewhere = "elsewhere"
)

// maxSpots is how many deposits are listed.
const maxSpots = 200

// addCalcium lists the calcium of a tree by the names of its vessels.
func (v *Vessels) addCalcium(t *tree, grains []grain) {
	v.Calcium.ThresholdHu = measured.Rounded(t.scale.calcium, 0)
	name := t.namesOfStations()
	for _, spot := range spotsOf(grains, t.scale.calcium, t.work.geometry.VoxelVolume()) {
		counts, best := map[string]int{}, ""
		for _, g := range spot {
			n := name[g.owner]
			if counts[n]++; best == "" || counts[n] > counts[best] {
				best = n
			}
		}
		v.addSpot(t.work, spot, best, true)
	}
	var sum deposit
	for i := range t.segments {
		sum = sum.plus(t.calciumOf(&t.segments[i]))
	}
	v.Calcium.VolumeMm3 = sum.value()
}

// namesOfStations are the names of the vessels by the number of the station.
func (t *tree) namesOfStations() []string {
	var out []string
	for ci := range t.courses {
		c := &t.courses[ci]
		if c.dead {
			continue
		}
		for k := range c.stations {
			i, _ := t.locate(ci, k)
			out = append(out, t.segments[i-t.offset].name)
		}
	}
	return out
}

func (v *Vessels) addSpot(w *work, spot []grain, region string, expected bool) {
	var middle Vec
	most := math.Inf(-1)
	for _, g := range spot {
		p := w.geometry.Place(float64(g.voxel.Slice), float64(g.voxel.Row), float64(g.voxel.Column))
		for axis := range middle {
			middle[axis] += p[axis] / float64(len(spot))
		}
		most = max(most, g.value)
		if expected {
			v.CalciumMask.Add(g.voxel.Slice, segment.Run{Row: g.voxel.Row, Start: g.voxel.Column, End: g.voxel.Column + 1})
		}
	}
	v.Calcium.Spots = append(v.Calcium.Spots, Spot{
		Region: region, ExpectedCourse: expected, Centre: w.place(middle), VolumeMm3: measured.Rounded(float64(len(spot))*w.geometry.VoxelVolume(), 1), MaxHu: most,
	})
}

// finishCalcium sorts the spots and cuts the list.
func (v *Vessels) finishCalcium() {
	c := &v.Calcium
	if c.Spots == nil {
		c.Spots = []Spot{}
	}
	slices.SortStableFunc(c.Spots, func(a, b Spot) int { return cmp.Compare(b.VolumeMm3, a.VolumeMm3) })
	if c.Omitted = max(0, len(c.Spots)-maxSpots); c.Omitted > 0 {
		c.Spots = c.Spots[:maxSpots]
	}
}

package closeup

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/spine"
)

// Focus is a small dense object with its measures.
type Focus struct {
	Centre spine.Place `json:"centre"`
	// DiametersMm are three extents at right angles, the longest first.
	DiametersMm [3]measured.Value `json:"diametersMm"`
	VolumeMm3   measured.Value    `json:"volumeMm3"`
	MeanHu      measured.Value    `json:"meanHu"`
	MaxHu       measured.Value    `json:"maxHu"`
	// EdgeHu is the value at which the object was taken to end: halfway between
	// what lies around it and its own.
	EdgeHu float64 `json:"edgeHu"`

	// Cells are those of the object in the view.
	Cells []int32 `json:"-"`
}

// What the sources of error stand for.
const (
	basisVoxel     = "voxel size and slice thickness"
	basisThreshold = "the threshold of the outline moved up and down"
	basisNoise     = "noise of the scan"
	basisPartial   = "voxels at the edge that hold tissue as well"
	basisAccuracy  = "evenness of the densities over the scan"

	// AccuracyHu is a working assumption for how even the values of a scanner are
	// over a scan.
	AccuracyHu = 5.0
)

// Measure measures the object that some connected cells hold, in tissue of about
// aroundHu. noiseHu is the spread of the values in even tissue.
func (v *View) Measure(part []int32, aroundHu, noiseHu float64) Focus {
	values := make([]int16, len(part))
	for k, i := range part {
		values[k] = v.Hu[i]
	}
	slices.Sort(values)
	peak := float64(values[len(values)*9/10])
	const step = 0.2 // of the way from the tissue to the object
	level := func(share float64) []int32 { return v.above(part, aroundHu+share*(peak-aroundHu)) }
	now, less, more := level(0.5), level(0.5+step), level(0.5-step)

	f := Focus{Cells: now, EdgeHu: measured.Rounded(aroundHu+0.5*(peak-aroundHu), 0)}
	centre, sum, highest := Vec{}, 0.0, int16(math.MinInt16)
	for _, i := range now {
		p := v.Place(int(i))
		centre = trunk.Along(centre, p, 1/float64(len(now)))
		sum += float64(v.Hu[i])
		highest = max(highest, v.voxel(p))
	}
	f.Centre = v.Where(centre)
	mean := sum / float64(len(now))
	for k, d := range v.axes(now) {
		mm, small, large := v.extent(now, d), v.extent(less, d), v.extent(more, d)
		f.DiametersMm[k] = measured.New(mm, 1, measured.Even(basisVoxel, v.Resolution(d)),
			measured.Source{Basis: basisThreshold, Minus: mm - small, Plus: large - mm}).NotBelow(0)
	}
	slices.SortStableFunc(f.DiametersMm[:], func(a, b measured.Value) int { return int(math.Copysign(1, b.Value-a.Value)) })
	cell := v.Grid.CellVolume()
	volume := cell * float64(len(now))
	surface := math.Cbrt(36 * math.Pi * volume * volume)
	blur := (v.Resolution(Vec{1, 0, 0}) + v.Resolution(Vec{0, 1, 0}) + v.Resolution(Vec{0, 0, 1})) / 3
	f.VolumeMm3 = measured.New(volume, 1, measured.Even(basisVoxel, surface*blur/4),
		measured.Source{Basis: basisThreshold, Minus: volume - cell*float64(len(less)), Plus: cell*float64(len(more)) - volume}).NotBelow(0)
	independent := max(1, volume/(v.VoxelVolume()*v.SliceMm/trunk.Length(v.Steps[0])))
	f.MeanHu = measured.New(mean, 0, measured.Even(basisNoise, 2*noiseHu/math.Sqrt(independent)), measured.Even(basisAccuracy, AccuracyHu),
		measured.Source{Basis: basisPartial, Plus: float64(highest) - mean})
	f.MaxHu = measured.New(float64(highest), 0, measured.Even(basisNoise, 2*noiseHu), measured.Even(basisAccuracy, AccuracyHu))
	return f
}

func (v *View) above(part []int32, hu float64) []int32 {
	var out []int32
	for _, i := range part {
		if float64(v.Hu[i]) >= hu {
			out = append(out, i)
		}
	}
	return out
}

func (v *View) extent(part []int32, d Vec) float64 {
	if len(part) == 0 {
		return 0
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, i := range part {
		at := trunk.Dot(v.Place(int(i)), d)
		low, high = min(low, at), max(high, at)
	}
	return high - low + v.Grid.Size[0]
}

// axes are the direction in which some cells reach farthest, the one across it in
// which they do, and the one across both.
func (v *View) axes(part []int32) [3]Vec {
	const count, turns = 96, 18
	var out [3]Vec
	most := 0.0
	turn := math.Pi * (3 - math.Sqrt(5))
	for k := range count { // spread evenly over half a ball
		z := (float64(k) + 0.5) / count
		sin, cos := math.Sincos(turn * float64(k))
		flat := math.Sqrt(1 - z*z)
		if d := (Vec{flat * cos, flat * sin, z}); v.extent(part, d) > most {
			most, out[0] = v.extent(part, d), d
		}
	}
	e1, e2 := Across(out[0])
	most = 0
	for k := range turns {
		sin, cos := math.Sincos(math.Pi * float64(k) / turns)
		if d := trunk.Along(trunk.Along(Vec{}, e1, cos), e2, sin); v.extent(part, d) > most {
			most, out[1], out[2] = v.extent(part, d), d, trunk.Along(trunk.Along(Vec{}, e1, -sin), e2, cos)
		}
	}
	return out
}

// Across are two directions at right angles to one of length 1.
func Across(d Vec) (e1, e2 Vec) {
	e1 = Vec{1, 0, 0}
	if math.Abs(d[0]) > 0.7 {
		e1 = Vec{0, 1, 0}
	}
	e1 = trunk.Along(e1, d, -trunk.Dot(e1, d))
	e1 = trunk.Along(Vec{}, e1, 1/trunk.Length(e1))
	return e1, Vec{d[1]*e1[2] - d[2]*e1[1], d[2]*e1[0] - d[0]*e1[2], d[0]*e1[1] - d[1]*e1[0]}
}

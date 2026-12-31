package stonefacts

import (
	"cmp"
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/stats"
)

// What a source of error accounts for.
const (
	basisVoxel     = "half a voxel at each edge"
	basisThreshold = "the threshold of the outline moved up and down"
	basisThin      = "voxels at the edge of a small focus that hold little of it"
	basisDiameters = "the errors of the three diameters"
	basisSurface   = "the outline moved by a quarter of a voxel"
	basisOutline   = "half of the voxels at the edge"
	basisNoise     = "the noise of the scan and the number of voxels"
	basisPartial   = "voxels at the edge that hold tissue as well"
	basisAccuracy  = "agreement of the density scale between scans"
	basisEnds      = "the distance from the last voxel to the skin and the place of the centre"
	basisAngle     = "the ray turned by 5 degrees"
	basisKidney    = "3 mm at the ends of the kidney"
	basisResidual  = "what is left of the motion between the scans"
)

// enoughForShape is the least number of voxels with a meaningful surface.
const enoughForShape = 30

// resolution is the size of a voxel along a direction. Slices that are thicker
// than their distance blur more than that.
func (n *neighbourhood) resolution(d Vec) float64 {
	slice := n.geometry.Steps[0]
	thick := trunk.Along(Vec{}, slice, n.thickness/trunk.Length(slice))
	return math.Hypot(math.Hypot(trunk.Dot(d, thick), trunk.Dot(d, n.geometry.Steps[1])), trunk.Dot(d, n.geometry.Steps[2]))
}

// coarsest is the largest side of a voxel, blur included.
func (n *neighbourhood) coarsest() float64 { return max(n.geometry.Largest(), n.thickness) }

// reliableVoxels is how many voxels a focus must be wide for a mean that the
// edge hardly changes: one is blurred on each side and two are left.
const reliableVoxels = 4

// thin reports whether the focus is less wide than that in any direction.
func (n *neighbourhood) thin() bool {
	return n.extent(n.axes()[2]) < reliableVoxels*n.coarsest()
}

// asReviewed is a value of a review, whose bound is rounded up and is therefore not
// worked out again from its parts.
func asReviewed(value float64, u *stats.Uncertainty, voxel string) measured.Value {
	basis := map[string]string{stats.SourceVoxel: voxel, stats.SourceThreshold: basisThreshold}
	sources := make([]measured.Source, len(u.Basis))
	for i, t := range u.Basis {
		sources[i] = measured.Even(cmp.Or(basis[t.Source], t.Source), t.PlusMinus)
	}
	v := measured.New(value, 1, sources...)
	v.Uncertainty.Low, v.Uncertainty.High = measured.Rounded(v.Value-u.PlusMinus, 1), measured.Rounded(v.Value+u.PlusMinus, 1)
	return v.NotBelow(0)
}

// size measures the outline. The volume and the largest diameter are those of the
// review, when there was one.
func (n *neighbourhood) size(reviewed *Reviewed) Size {
	now, less, more := n.at(n.edge), n.at(n.edge+n.step), n.at(n.edge-n.step)
	// How a measure changes when the threshold moves.
	threshold := func(of func(*region) float64) measured.Source {
		at, low, high := of(now), of(less), of(more)
		return measured.Source{Basis: basisThreshold, Minus: max(0, at-low, at-high), Plus: max(0, high-at, low-at)}
	}
	// Of a focus that is thin for the voxels, the edges fall below the threshold.
	// It can reach as far as the density is above that of the tissue around.
	seen := n.region
	if n.thin() {
		seen = n.at(n.background + n.step)
	}
	partial := func(of func(*region) float64) measured.Source {
		return measured.Source{Basis: basisThin, Plus: max(0, of(seen)-of(n.region))}
	}
	along := func(d Vec) measured.Value {
		extent := func(r *region) float64 { return r.extent(d) }
		return measured.New(n.extent(d), 1, measured.Even(basisVoxel, n.resolution(d)), threshold(extent), partial(extent)).NotBelow(0)
	}
	s := Size{Voxels: len(n.voxels), ThresholdHu: measured.Rounded(n.edge, 0), ThresholdStepHu: measured.Rounded(n.step, 0)}
	steps := n.geometry.Steps
	s.VoxelMm = [3]float64{n.thickness, trunk.Length(steps[1]), trunk.Length(steps[2])}

	longest, ends := n.longest()
	direction := Vec{1, 0, 0}
	if apart := trunk.Minus(ends[1], ends[0]); trunk.Length(apart) > 0 {
		direction = trunk.Along(Vec{}, apart, 1/trunk.Length(apart))
	}
	s.Ends = ends
	s.LargestDiameterMm = measured.New(longest, 1, measured.Even(basisVoxel, n.resolution(direction)),
		threshold(func(r *region) float64 { d, _ := r.longest(); return d }),
		partial(func(r *region) float64 { return r.extent(direction) })).NotBelow(0)
	for i, axis := range n.axes() {
		s.Principal[i] = Principal{Mm: along(axis), Direction: axis}
	}
	// Two axes that spread alike can have their extents the other way round.
	for i := range 2 {
		for j := i; j >= 0; j-- {
			if s.Principal[j].Mm.Value < s.Principal[j+1].Mm.Value {
				s.Principal[j], s.Principal[j+1] = s.Principal[j+1], s.Principal[j]
			}
		}
	}
	s.Patient = Axes{along(Vec{1, 0, 0}), along(Vec{0, 1, 0}), along(Vec{0, 0, 1})}
	surface := n.surface()
	if reviewed != nil {
		s.VolumeMm3 = asReviewed(reviewed.VolumeMm3, reviewed.VolumeError, basisOutline)
		s.LargestDiameterMm = asReviewed(reviewed.LargestDiameterMm, reviewed.DiameterError, basisVoxel)
	} else {
		quarter := (n.resolution(Vec{1, 0, 0}) + n.resolution(Vec{0, 1, 0}) + n.resolution(Vec{0, 0, 1})) / 3 / 4
		s.VolumeMm3 = measured.New(n.volume(), 1, measured.Even(basisSurface, surface*quarter), threshold((*region).volume)).NotBelow(0)
	}
	s.EllipsoidVolumeMm3 = ellipsoid(s.Patient)
	if s.Voxels < enoughForShape {
		s.SphericityReason = "the focus has fewer than 30 voxels"
	} else {
		v := measured.Rounded(min(1, math.Cbrt(math.Pi)*math.Pow(6*n.volume(), 2.0/3)/surface), 2)
		s.Sphericity = &v
	}
	return s
}

// ellipsoid is the volume of an ellipsoid with three diameters.
func ellipsoid(a Axes) measured.Value {
	volume := math.Pi / 6
	below, above := 0.0, 0.0
	for _, d := range [3]measured.Value{a.LeftRightMm, a.FrontBackMm, a.HeadFeetMm} {
		volume *= d.Value
		below = math.Hypot(below, (d.Value-d.Uncertainty.Low)/d.Value)
		above = math.Hypot(above, (d.Uncertainty.High-d.Value)/d.Value)
	}
	return measured.New(volume, 1, measured.Source{Basis: basisDiameters, Minus: min(1, below) * volume, Plus: above * volume})
}

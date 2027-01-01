package stonefacts

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
)

const (
	// enoughCore is the least number of voxels of a core.
	enoughCore = 8
	// effective is how many neighbouring voxels count as one independent value of
	// the noise.
	effective = 8
	// clipped is the number of voxels with exactly the largest value that shows a
	// scale that ends there, from clippedHu on.
	clipped, clippedHu = 5, 2000
)

// density describes the values. volume is the size with its error.
func (n *neighbourhood) density(s *Size, o *Options) Density {
	all := n.values(n.voxels)
	core, rim := n.coreAndRim(all)
	m, sd := mean(all), spread(all)
	sorted := slices.Sorted(slices.Values(all))
	top := sorted[len(sorted)-1]
	d := Density{MinReliableDiameterMm: measured.Rounded(reliableVoxels*n.coarsest(), 1), BackgroundHu: measured.Rounded(n.background, 0), Bias: BiasNone}
	d.MeanReliable = !n.thin()

	// noiseSource is twice the standard error of a mean of count voxels.
	accuracy := measured.Even(basisAccuracy, o.DensityAccuracyHu)
	noiseSource := func(count int) measured.Source {
		if math.IsNaN(n.noise) {
			return measured.Even("the spread of the focus itself, as there is no even tissue to measure the noise", 2*sd/math.Sqrt(max(1, float64(count)/effective)))
		}
		return measured.Even(basisNoise, 2*n.noise/math.Sqrt(max(1, float64(count)/effective)))
	}
	if !math.IsNaN(n.noise) {
		v := measured.Rounded(n.noise, 1)
		d.NoiseSdHu = &v
	}
	material := n.material(m, s.VolumeMm3, o.ScaleMaxHu)
	if len(core) >= enoughCore {
		c := measured.New(mean(core), 0, noiseSource(len(core)), accuracy)
		d.CoreHu = &c
		difference := measured.New(mean(core)-mean(rim), 0, noiseSource(len(core)), noiseSource(len(rim)))
		d.CoreRimDifferenceHu = &difference
		// The middle value leaves out those that the edge still reaches in thick
		// slices.
		material = max(m, mean(core), slices.Sorted(slices.Values(core))[len(core)/2]) + noiseSource(len(core)).Plus
	} else {
		d.CoreReason = "without its outermost voxels the focus has fewer than 8 left"
	}
	partial := measured.Source{Basis: basisPartial, Plus: material - m}
	d.MeanHu = measured.New(m, 0, noiseSource(len(all)), accuracy, partial)
	if noise := noiseSource(len(all)); partial.Plus > math.Hypot(noise.Plus, accuracy.Plus) {
		d.Bias = BiasLow
	}
	d.MedianHu = measured.New(sorted[len(sorted)/2], 0, noiseSource(len(all)), accuracy, partial)
	one := noiseSource(1)
	one.Minus *= max(1, math.Sqrt(2*math.Log(float64(len(all))))/2) // the largest of many values is one raised by noise
	d.MaxHu = measured.New(top, 0, one, accuracy, measured.Source{Basis: basisPartial, Plus: max(0, material-top)})
	d.SdHu = measured.New(sd, 0, measured.Even(basisNoise, 2*sd/math.Sqrt(2*max(1, float64(len(all))/effective)))).NotBelow(0)

	d.SaturatedVoxels = saturated(all, top, o.ScaleMaxHu)
	d.Saturated = d.SaturatedVoxels > 0
	return d
}

// coreAndRim parts the values of the focus: those of the voxels with all neighbours in
// it, and the others.
func (n *neighbourhood) coreAndRim(all []float64) (core, rim []float64) {
	for i, v := range n.voxels {
		if n.enclosed(v) {
			core = append(core, all[i])
		} else {
			rim = append(rim, all[i])
		}
	}
	return core, rim
}

// saturated counts the values at the end of the scale: from scaleMax on, or else those
// equal to the largest one, top, when they show that the scale ends there.
func saturated(all []float64, top, scaleMax float64) int {
	atEnd, atTop := 0, 0
	for _, v := range all {
		if v >= scaleMax {
			atEnd++
		}
		if v == top {
			atTop++
		}
	}
	if atEnd == 0 && top >= clippedHu && atTop >= clipped {
		return atTop
	}
	return atEnd
}

// material is the largest density the material can have for what the scan shows:
// blur spreads the density over more voxels and keeps its sum, so the sum over
// the focus and its surroundings is divided by the smallest volume it can have.
func (n *neighbourhood) material(m float64, volume measured.Value, most float64) float64 {
	sum := 0.0
	for _, v := range slices.Concat(n.voxels, n.near) {
		sum += max(0, n.value(v)-n.background) * n.geometry.VoxelVolume()
	}
	least := max(volume.Uncertainty.Low, n.geometry.VoxelVolume()/2)
	return max(m, min(most, n.background+sum/least))
}

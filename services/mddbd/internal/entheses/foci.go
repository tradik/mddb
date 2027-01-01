package entheses

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
)

const (
	// leastCells is the least size of a dense part that is looked at.
	leastCells = 4
	// shellMm is how far around a focus the tissue around it is taken.
	shellMm = 4
	// growSteps is how many cells a focus reaches beyond the threshold at most, and
	// growShare the part of its rise that a cell of it must have.
	growSteps, growShare = 2, 0.3
	// gapStep is the distance of the samples between a focus and the bone.
	gapStep  = 0.5
	basisGap = "voxel size and slice thickness"
)

// foci are the small dense parts near the sites of a side. beside counts those
// next to gas.
func (s *scene) foci(sites []Site) (out []Focus, beside int) {
	for _, part := range s.small {
		if len(part) < leastCells || slices.ContainsFunc(part, func(i int32) bool { return s.AtEdge(int(i), s.mm) }) {
			continue
		}
		centre := s.middle(part)
		site, mm := nearest(sites, centre)
		if i, _ := s.Cell(centre); mm > s.opts.MaxDistanceMm || s.filled[i] || s.inMarrow(centre) { // dense places in the marrow are bone
			continue
		}
		shell, gas := s.around(part)
		if gas {
			beside++
			continue
		}
		f := Focus{Focus: s.Measure(s.grow(part, shell), shell, s.noise), Site: site.Name, Side: site.Side}
		if f.VolumeMm3.Value < s.opts.LeastVolumeMm3 || runsAlong(part, f.DiametersMm[0].Value, s.awayBone) {
			continue
		}
		s.locate(&f, sites)
		s.gap(&f, shell)
		s.name(&f, sites, shell)
		out = append(out, f)
	}
	return out, beside
}

func (s *scene) middle(part []int32) Vec {
	sum := Vec{}
	for _, i := range part {
		sum = trunk.Along(sum, s.Place(int(i)), 1/float64(len(part)))
	}
	return sum
}

// locate sets the site and what Compare matches by.
func (s *scene) locate(f *Focus, sites []Site) {
	site, mm := nearest(sites, f.Centre.Mm)
	f.Site, f.Side, f.SiteDistanceMm = site.Name, site.Side, measured.Rounded(mm, 0)
	f.FromHeadMm = trunk.Minus(f.Centre.Mm, s.head)
	for axis := range f.FromHeadMm {
		f.FromHeadMm[axis] = measured.Rounded(f.FromHeadMm[axis], 0)
	}
}

// around is the median of the tissue around a part, without what is dense, and
// whether gas lies there.
func (s *scene) around(part []int32) (hu float64, gas bool) {
	seen := map[int32]int{}
	next := part
	for _, i := range part {
		seen[i] = 0
	}
	var values []int16
	for step := 1; step <= shellMm; step++ {
		var ring []int32
		for _, i := range next {
			closeup.Around(&s.Grid, int(i), func(j int, _ float64) {
				k := int32(j) // #nosec G115 -- a cell of the grid
				if _, ok := seen[k]; ok {
					return
				}
				seen[k] = step
				ring = append(ring, k)
				gas = gas || s.Hu[j] < gasHu
				if step > 1 && float64(s.Hu[j]) < s.denseHu { // the first ring is the blur of the edge
					values = append(values, s.Hu[j])
				}
			})
		}
		next = ring
	}
	if len(values) == 0 {
		return s.soft, gas
	}
	slices.Sort(values)
	return float64(values[len(values)/2]), gas
}

// grow adds the edge of a focus that lies below the threshold.
func (s *scene) grow(part []int32, shell float64) []int32 {
	values := make([]int16, len(part))
	set := map[int32]bool{}
	for k, i := range part {
		values[k], set[i] = s.Hu[i], true
	}
	least := shell + growShare*(float64(slices.Max(values))-shell)
	out, next := slices.Clone(part), part
	for range growSteps {
		var ring []int32
		for _, i := range next {
			closeup.Around(&s.Grid, int(i), func(j int, _ float64) {
				k := int32(j) // #nosec G115 -- a cell of the grid
				if !set[k] && !s.bone[j] && float64(s.Hu[j]) >= least {
					set[k] = true
					ring = append(ring, k)
				}
			})
		}
		out, next = append(out, ring...), ring
	}
	return out
}

// nearestBone is the cell of bone closest to a place, which is about mm away.
func (s *scene) nearestBone(a Vec, mm float64) (b Vec, best float64) {
	b, best = a, math.Inf(1)
	n := int(mm/s.mm) + 1
	for dz := -n; dz <= n; dz++ {
		for dy := -n; dy <= n; dy++ {
			for dx := -n; dx <= n; dx++ {
				q := Vec{a[0] + float64(dx)*s.mm, a[1] + float64(dy)*s.mm, a[2] + float64(dz)*s.mm}
				i, ok := s.Cell(q)
				if d := trunk.Length(trunk.Minus(q, a)); ok && s.bone[i] && d < best {
					b, best = q, d
				}
			}
		}
	}
	return b, best
}

// gap measures how clearly a focus is separate from bone: by how far it is, and by
// how far the values fall in between.
func (s *scene) gap(f *Focus, shell float64) {
	if !slices.Contains(s.bone, true) {
		f.DistanceToBoneMm, f.SeparateConfidence = measured.New(0, 0), 1
		return
	}
	from, least := f.Cells[0], float32(math.Inf(1))
	for _, i := range f.Cells {
		if s.awayBone[i] < least {
			from, least = i, s.awayBone[i]
		}
	}
	a := s.Place(int(from))
	b, best := s.nearestBone(a, math.Sqrt(float64(least)))
	way := trunk.Minus(b, a)
	resolution := s.Resolution(trunk.Along(Vec{}, way, 1/best))
	f.DistanceToBoneMm = measured.New(best-s.mm, 1, measured.Even(basisGap, resolution)).NotBelow(0)
	lowest := math.Inf(1)
	for at := 0.0; at <= best; at += gapStep {
		hu, _ := s.At(trunk.Along(a, way, at/best))
		lowest = min(lowest, hu)
	}
	f.GapHu = new(measured.Rounded(lowest, 0))
	fall := (s.denseHu - lowest) / max(1, s.denseHu-shell)
	far := (best - s.mm) / (2 * resolution)
	f.SeparateConfidence = round2((clip(fall) + clip(far)) / 2)
}

func clip(v float64) float64 { return max(0, min(1, v)) }

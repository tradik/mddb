package spine

import (
	"context"
	"math"
)

// vertebrae measures the bodies. The list has a nil where there is none.
func (a *analysis) vertebrae(ctx context.Context) ([]*Vertebra, error) {
	flare := a.levels.flare()
	out := make([]*Vertebra, len(a.levels.bodies))
	err := parallel(ctx, len(out), func(i int) {
		if b := a.levels.bodies[i]; b != nil {
			out[i] = a.vertebra(i, b, &flare)
		}
	})
	return out, err
}

func (a *analysis) vertebra(i int, b *body, flare *outline) *Vertebra {
	f, bone := a.field, a.survey.bone
	h := heights(b.top, b.bottom, b.waist[back], b.waist[front], b.width)
	v := &Vertebra{
		Level: i + 1, Label: a.names.all[i+1], Centre: a.at(b.frame.origin),
		Heights:          h.rounded(),
		WedgeRatio:       rounded(h.AnteriorMm/h.PosteriorMm, 2),
		BiconcavityRatio: rounded(2*h.MiddleMm/(h.AnteriorMm+h.PosteriorMm), 2),
		DepthMm:          rounded(b.depth, 1), WidthMm: rounded(b.width, 1),
		UpperEndplate: a.endplate(b.frame, b.top.flat, &b.waist), LowerEndplate: a.endplate(b.frame, b.bottom.flat, &b.waist),
		Mask: a.mask(b, a.series.Dims), Metal: b.hasMetal(a.metal),
	}
	v.VolumeMl = rounded(float64(v.Mask.Count())*math.Abs(a.steps[0].dot(a.steps[1].cross(a.steps[2])))/1000, 1)
	bounds, _ := v.Mask.Bounds()
	v.Box = boxOf(bounds)
	if hu := f.trabecular(b); !math.IsNaN(hu) {
		hu = rounded(hu, 0)
		v.TrabecularHu = &hu
	}
	if mm, ok := f.canalDepth(b, bone); ok {
		mm = rounded(mm, 1)
		v.CanalMm = &mm
	}
	v.UpperRim, v.LowerRim = a.rimOf(b, 1, flare), a.rimOf(b, -1, flare)
	v.Confidence = min(a.clear(a.levels.discs[i]), a.clear(a.levels.discs[i+1]))
	if v.Metal {
		v.Confidence = rounded(v.Confidence/2, 2)
	}
	return v
}

func (h Heights) rounded() Heights {
	return Heights{rounded(h.AnteriorMm, 1), rounded(h.MiddleMm, 1), rounded(h.PosteriorMm, 1)}
}

// clearContrast is the difference in HU between a disc and its endplates from
// which on an edge counts as clear.
const clearContrast = 200

// clear is the confidence in the endplates beside a disc: how much of them shows
// an edge, how strong it is, and what thick slices take from it.
func (a *analysis) clear(d *disc) float64 {
	found := min(d.above.found, d.below.found)
	contrast := 2 * (min(d.edges[0], d.edges[1]) - d.base)
	thin := thickWarning / max(thickWarning, a.field.slice)
	return rounded(clamped(found*min(1, contrast/clearContrast)*(0.5+0.5*thin), 0, 1), 2)
}

func (a *analysis) rimOf(b *body, side float64, flare *outline) Rim {
	volume, extent, tip := a.field.rim(b, side, flare, a.survey.bone)
	if volume == 0 {
		return Rim{}
	}
	at := a.at(tip)
	return Rim{VolumeMl: rounded(volume, 2), ExtentMm: rounded(extent, 1), Tip: &at}
}

// endplate describes the plane p over a frame, up to the outline o.
func (a *analysis) endplate(f frame, p plane, o *outline) Endplate {
	on := func(ray int) Place {
		u, v := direction(ray)
		u, v = u*o[ray], v*o[ray]
		return a.at(f.place(u, v, p.at(u, v)))
	}
	up := f.tilted(p).up
	toBack, toLeft := lean(up)
	return Endplate{
		Centre: a.at(f.place(0, 0, p.a)), Normal: Vec{rounded(up[0], 4), rounded(up[1], 4), rounded(up[2], 4)},
		Front: on(front), Back: on(back), Left: on(left), Right: on(right),
		SagittalDegrees: rounded(toBack, 1), CoronalDegrees: rounded(toLeft, 1),
	}
}

// spaces measures the discs and the bodies against each other.
func (a *analysis) spaces(s *Spine) {
	for i, d := range a.levels.discs {
		if !d.ok {
			continue
		}
		label := a.names.disc(i)
		top, bottom := d.surfaces()
		h := heights(top, bottom, d.depth/2, d.depth/2, d.width)
		inside := a.field.discContent(d, a.survey.bone, a.series.Dims)
		s.Discs = append(s.Discs, Disc{
			UpperLevel: i, LowerLevel: i + 1, Label: label,
			Centre: a.at(d.frame.origin), Normal: Vec{rounded(d.frame.up[0], 4), rounded(d.frame.up[1], 4), rounded(d.frame.up[2], 4)},
			Box: boxOf(inside.box), Heights: h.rounded(),
			WedgeDegrees: rounded(degrees(d.above.flat.c)-degrees(d.below.flat.c), 1),
			MeanHu:       rounded(inside.mean, 0), GasMl: rounded(inside.gasMl, 2),
			Confidence: a.clear(d),
		})
		if a.field.slice <= calciumSlice {
			s.Discs[len(s.Discs)-1].CalciumMl = pointer(inside.calciumMl, 2)
		}
		if !a.levels.shows(a.field, a.series.Dims, i) {
			continue
		}
		depth := d.lower.wall(front) + d.lower.wall(back)
		sagittal, coronal := a.field.offset(a.levels, i)
		s.Alignments = append(s.Alignments, Alignment{
			UpperLevel: i, LowerLevel: i + 1, Label: label,
			SagittalMm: rounded(sagittal, 1), SagittalPercent: rounded(100*sagittal/depth, 0),
			CoronalMm: rounded(coronal, 1), CoronalPercent: rounded(100*coronal/depth, 0),
		})
	}
}

// curves lists the angles between end levels.
func (a *analysis) curves(s *Spine) {
	byLevel := map[int]*Vertebra{}
	for i := range s.Vertebrae {
		byLevel[s.Vertebrae[i].Level] = &s.Vertebrae[i]
	}
	add := func(kind string, from, to int) {
		upper, lower := byLevel[from], byLevel[to]
		if upper == nil || lower == nil {
			return
		}
		s.Curvatures = append(s.Curvatures, Curvature{
			Kind: kind, FromLevel: from, ToLevel: to, From: upper.Label, To: lower.Label,
			SagittalDegrees: rounded(upper.UpperEndplate.SagittalDegrees-lower.LowerEndplate.SagittalDegrees, 1),
			CoronalDegrees:  rounded(upper.UpperEndplate.CoronalDegrees-lower.LowerEndplate.CoronalDegrees, 1),
		})
	}
	n := len(s.Vertebrae)
	add(CurveVisible, s.Vertebrae[0].Level, s.Vertebrae[n-1].Level)
	labels := map[string]int{}
	for level, v := range byLevel {
		labels[v.Label] = level
	}
	add(CurveLumbar, labels["L1"], labels["L5"])
	var from, to int
	largest := -1.0
	for i := range s.Vertebrae {
		for j := i + 1; j < n; j++ {
			angle := math.Abs(s.Vertebrae[i].UpperEndplate.CoronalDegrees - s.Vertebrae[j].LowerEndplate.CoronalDegrees)
			if angle > largest {
				from, to, largest = s.Vertebrae[i].Level, s.Vertebrae[j].Level, angle
			}
		}
	}
	add(CurveLargestCoronal, from, to)
	for _, c := range a.opts.Curves {
		add(CurveRequested, c.From, c.To)
	}
}

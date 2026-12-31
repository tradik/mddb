package vessels

import (
	"context"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
)

// result puts the answer together: the phase first, since it decides what can be
// followed.
func (w *work) result(ctx context.Context) (*Vessels, error) {
	v := &Vessels{
		Contrast: w.phase(), SmallestCalibreMm: measured.Rounded(w.smallest, 1), Options: w.opts, Aorta: w.aorta,
		Variants: []string{}, Pairs: []Pair{}, PlacesToReview: []Review{}, Warnings: []string{}, Limits: limits(w.smallest),
	}
	v.CalciumMask, _ = segment.NewMask(w.in.Series.Dims) // the dimensions were checked before
	v.VenaCava = w.venaCava(&v.Contrast)
	for _, plan := range w.plans(v) {
		s, err := w.system(ctx, v, plan)
		if err != nil {
			return nil, err
		}
		v.Systems = append(v.Systems, *s)
		v.TreeAvailable = v.TreeAvailable || s.Available
	}
	if v.TreeAvailable {
		v.TreeStatement = "The branches listed under systems were followed. " + v.Contrast.Statement
	} else {
		// The arterial system says best why.
		v.TreeReason = v.Systems[0].Reason
		v.TreeStatement = v.Systems[0].Statement
	}
	if v.Contrast.State == StateNone {
		if err := w.nativeCalcium(ctx, v); err != nil {
			return nil, err
		}
	}
	v.finishCalcium()
	w.warn(v)
	return v, nil
}

// system follows and measures one system.
func (w *work) system(ctx context.Context, v *Vessels, p plan) (*System, error) {
	s := &System{System: p.system, Reason: p.reason, Statement: p.why, Nodes: []Node{}, Segments: []Segment{}, Vessels: []Vessel{}, Coverage: emptyCoverage(p.why)}
	switch {
	case p.system == Arterial:
		trunk, nodes := w.trunkOfAorta()
		s.Segments, s.Nodes = append(s.Segments, trunk), nodes
	case p.system == Venous && v.VenaCava != nil:
		trunk, nodes := w.trunkOfCava(v.VenaCava)
		s.Segments, s.Nodes = append(s.Segments, trunk), nodes
	}
	if p.reason != "" {
		return s, nil
	}
	t, err := w.grow(ctx, &p)
	if err != nil {
		return nil, err
	}
	t.disturb()
	t.nodes, t.offset = s.Nodes, len(s.Segments)
	t.divide()
	kidneys := map[string]int{}
	switch p.system {
	case Arterial:
		kidneys = t.nameArteries()
	case Venous:
		kidneys = t.nameVeins()
	case Portal:
		if !t.namePortal() {
			s.Reason, s.Statement = ReasonNotFound, "No vein leads from the liver to the spleen or down in front of the spine that could be told from the vessels beside it."
			s.Coverage = emptyCoverage(s.Statement)
			return s, nil
		}
	}
	var grains []grain
	if s.Mask, grains, err = t.fill(ctx); err != nil {
		return nil, err
	}
	places, unresolved := t.reviews()
	v.PlacesToReview = append(v.PlacesToReview, places...)
	s.Available, s.Statement = true, "The branches were followed as far as Coverage says."
	s.Nodes, s.Segments, s.Vessels = t.nodes, append(s.Segments, t.segmentsOf()...), t.vesselsOf()
	s.Coverage = t.coverage(unresolved)
	if t.touching {
		v.Warnings = append(v.Warnings, "Vessels of the "+p.system+" system touch vessels of another one with the same density. Where they were parted is an estimate.")
	}
	if p.system == Arterial {
		v.addCalcium(t, grains)
	}
	v.variants(p.system, kidneys, w)
	v.pairs(s.Vessels)
	return s, nil
}

func emptyCoverage(why string) Coverage {
	return Coverage{Statement: "No branch was followed. " + why, Generations: []Generation{}, Ends: map[string]int{}, Unresolved: []Unresolved{}}
}

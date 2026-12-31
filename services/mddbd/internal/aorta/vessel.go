package aorta

import (
	"context"
	"math"
	"sort"
)

const (
	// sectionMm is the distance of the cross-sections.
	sectionMm = 2.5
	// lineSigma is over how many cross-sections the centreline is smoothed.
	lineSigma = 2.0
	passes    = 3
	// roundEnough is from which part of a round edge on the radius of a circle
	// of the survey is trusted.
	roundEnough = 0.75
	// clearEnough is the part of the outline that has to show.
	clearEnough = 0.6
	// What it costs to leave the radius to expect: little where the blood itself
	// shows, more where the vessel touches tissue of the same density, and most
	// where its own outline was not round.
	priorCostContrast = 0.1
	priorCost         = 0.35
	priorCostUnclear  = 1.6
	// ovalLimit is the smallest ratio of the diameters at which soft tissue
	// beside contrast agent counts as part of the vessel, trustLimit that at
	// which an outline without contrast agent is taken as it is.
	ovalLimit  = 0.8
	trustLimit = 0.9
	// widerLimit: an outline that is this many times wider than the vessel above
	// and below is a wide vessel. Muscles that touch it do not add as much.
	widerLimit = 1.7
)

// section is a cross-section with its outline.
type section struct {
	frame
	outline
	shape shape
	// limit is the diameter with all soft tissue that is not parted from the
	// vessel, 0 where the outline did not leave any out.
	limit float64
	// whole: the scan shows all of it.
	whole bool
	details
	// errors are those of the diameters, where they are given in the answer.
	errors diameterErrors
}

// vessel is a line with its cross-sections, downstream.
type vessel struct {
	sections []section
	contrast bool
	soft     float64
}

// refine finds the outline in the cross-sections along a line and moves the line
// into their middles, a few times.
func (f *field) refine(ctx context.Context, line []node, soft float64) (*vessel, error) {
	v := &vessel{soft: soft}
	for pass := range passes {
		at := frames(line)
		if pass == 0 {
			v.contrast = f.contrastIn(at, soft)
		}
		v.sections = make([]section, len(line))
		err := parallel(ctx, len(line), func(i int) { v.sections[i] = v.outlineOf(f, at[i], line[i]) })
		if err != nil {
			return nil, err
		}
		v.steady(0)
		if pass < passes-1 {
			line = resampled(smoothLine(v.expect(line), lineSigma))
		}
	}
	return v, nil
}

// expect is the line through the middles of the outlines, with the radius to
// expect in the next pass.
func (v *vessel) expect(line []node) []node {
	out := make([]node, len(line))
	for i := range v.sections {
		s := &v.sections[i]
		out[i] = node{
			at: s.place(s.shape.x, s.shape.y, 0), prior: s.shape.equivalent() / 2,
			trusted: v.contrast || s.whole && s.clear() >= clearEnough && s.shape.shortest >= trustLimit*s.shape.longest,
		}
	}
	bridge(out)
	for i := range v.sections {
		if own := v.sections[i].shape.equivalent() / 2; !out[i].trusted && own > widerLimit*out[i].prior {
			out[i].prior, out[i].trusted = own, true
		}
	}
	return out
}

// contrastIn tells whether the blood along a line holds contrast agent.
func (f *field) contrastIn(at []frame, soft float64) bool {
	values := make([]float64, len(at))
	for i := range at {
		values[i] = f.patchAt(&at[i], 3).middle(3)
	}
	return median(values) > soft+contrastAboveSoft
}

// median is the middle one of the values, 0 without any.
func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	return sorted[len(sorted)/2]
}

// tissueAt are the values to look for the wall with.
func (v *vessel) tissueAt(p *patch, n node) tissue {
	t := tissue{soft: v.soft, lumen: max(bloodLow, p.middle(0.5*n.prior)), contrast: v.contrast, prior: n.prior, priorCost: priorCost}
	if t.contrast {
		t.lumen, t.priorCost = max(t.lumen, v.soft+contrastAboveSoft), priorCostContrast
	}
	return t
}

// outlineOf traces a cross-section.
func (v *vessel) outlineOf(f *field, at frame, n node) section {
	p := f.patchAt(&at, 1.8*n.prior+15)
	t := v.tissueAt(p, n)
	o := t.trace(p, true)
	s := section{frame: at, outline: *o, shape: o.shape(), whole: true}
	var inner *outline
	switch {
	case !t.contrast && !n.trusted:
		t.priorCost = priorCostUnclear
		inner = t.trace(p, true)
	case t.contrast && s.shape.shortest < ovalLimit*s.shape.longest:
		// A muscle or the vena cava that touches the vessel makes it oval; a
		// layer inside its wall hardly does.
		inner = t.trace(p, false)
	}
	if inner != nil {
		if whole := inner.shape(); whole.area < s.shape.area {
			s.limit = s.shape.equivalent()
			s.outline, s.shape = *inner, whole
		}
	}
	for i, r := range s.radii {
		s.whole = s.whole && int(r/radiusStep) < p.ends[i]
	}
	return s
}

// steady replaces every radius by the median of those in the same direction in
// the cross-sections beside it, so that a neighbour that touches the vessel over
// a few mm does not show as a part of it. It begins at a cross-section.
func (v *vessel) steady(from int) {
	const beside = 2
	before := make([]outline, len(v.sections))
	for i := range v.sections {
		before[i] = v.sections[i].outline
	}
	for i := from; i < len(v.sections); i++ {
		s := &v.sections[i]
		for ray := range rays {
			values := make([]float64, 0, 2*beside+1)
			for k := max(0, i-beside); k <= min(len(before)-1, i+beside); k++ {
				values = append(values, before[k].radii[ray])
			}
			s.radii[ray] = median(values)
			if math.Abs(s.radii[ray]-before[i].radii[ray]) > 1 {
				s.edge[ray] = 0
			}
		}
		s.smooth()
		s.shape = s.outline.shape()
	}
}

// smooth takes the steps of the samples out of an outline.
func (o *outline) smooth() {
	before := o.radii
	for i := range o.radii {
		o.radii[i] = (before[(i+rays-1)%rays] + 2*before[i] + before[(i+1)%rays]) / 4
	}
}

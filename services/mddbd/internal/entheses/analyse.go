package entheses

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
	"mddb/internal/wall"
)

// thinSliceMm is the slice above which small foci are missed.
const thinSliceMm = 2

// Bytes is about the memory Analyse needs at most for a series, without the voxels
// Reader holds itself. For a series that is no volume it is 0.
func Bytes(s Series) int64 {
	g, err := trunk.NewGeometry(s)
	if err != nil {
		return 0
	}
	return bytesOf(g)
}

func bytesOf(g *trunk.Geometry) int64 {
	const farthest = 130 // from the middle to a femoral head
	return trunk.PlanesBytes(g, trunk.Everything) +
		closeup.MostBytes(g, outMm+farthest+acrossMm, frontMm+backMm, downMm+upMm, cellMm, bytesPerCell)
}

// Analyse looks for calcium at the attachments of tendons. The error is a
// *trunk.Refusal for a series that is no CT volume or needs too much memory, wraps
// ErrOptions for options out of range, and is that of ctx after a cancellation.
// Whatever else keeps the sites from being judged is in the result.
func Analyse(ctx context.Context, in Input, opts Options) (*Entheses, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	g, err := trunk.NewGeometry(in.Series)
	if err != nil {
		return nil, err
	}
	if need := bytesOf(g); need > opts.MaxBytes {
		return nil, trunk.RefuseSize(need, opts.MaxBytes)
	}
	out := newEntheses(&in, g, opts)
	if out.SliceMm > opts.MaxSliceMm+0.01 || out.InPlaneMm > opts.MaxInPlaneMm {
		out.because(ReasonCoarse, "Voxels of %.1f mm in the slice and %.1f mm across the slices are too coarse for small foci; the limits are %.1f and %.1f mm.",
			out.InPlaneMm, out.SliceMm, opts.MaxInPlaneMm, opts.MaxSliceMm)
		return out, ctx.Err()
	}
	planes, err := trunk.NewPlanes(ctx, in.Series, g, trunk.Everything)
	if err != nil {
		return nil, fmt.Errorf("entheses: %w", err)
	}
	pelvis, ok := wall.FindPelvis(planes)
	if !ok {
		out.because(ReasonNoPelvis, "Both hip joints, the pubic bones and the iliac spines have to be in the scan, and the femoral heads must be of bone.")
		return out, ctx.Err()
	}
	for side := range 2 {
		if err := out.look(ctx, &in, g, pelvis, side); err != nil {
			return nil, fmt.Errorf("entheses: %w", err)
		}
	}
	out.finish()
	return out, ctx.Err()
}

func newEntheses(in *Input, g *trunk.Geometry, opts Options) *Entheses {
	return &Entheses{
		Status: StatusNotAssessable, Statement: statements[StatusNotAssessable], Reasons: []Reason{}, PlacesToReview: []PlaceToReview{}, Foci: []Focus{}, Sites: []Site{},
		Iliopsoas: Iliopsoas{Level: levelText, Right: Muscle{Reason: reasonNoLevel}, Left: Muscle{Reason: reasonNoLevel}},
		Heads:     []Place{}, Assessed: []string{}, NotAssessed: notAssessed(), Warnings: []string{}, Limits: limits(),
		SliceMm: round2(closeup.SliceMm(in.Series, g)), InPlaneMm: round2(max(trunk.Length(g.Steps[1]), trunk.Length(g.Steps[2]))),
		ContrastAgent: in.ContrastAgent, Options: opts,
	}
}

func (out *Entheses) because(code, format string, args ...any) {
	out.Reasons = append(out.Reasons, Reason{code, fmt.Sprintf(format, args...)})
}

// look measures one side.
func (out *Entheses) look(ctx context.Context, in *Input, g *trunk.Geometry, pelvis *wall.Pelvis, side int) error {
	s, err := newScene(ctx, in, g, pelvis, side, out.Options)
	if err != nil {
		return err
	}
	sites := s.sites()
	if err := ctx.Err(); err != nil {
		return err
	}
	foci, beside := s.foci(sites)
	foci = append(foci, s.spurs(sites)...)
	for i := range foci {
		for k := range sites {
			if sites[k].Name == foci[i].Site {
				sites[k].Foci++
			}
		}
	}
	out.Foci, out.Sites, out.BowelContent = append(out.Foci, foci...), append(out.Sites, sites...), out.BowelContent+beside
	out.ThresholdHu, out.SoftTissueHu, out.NoiseHu = max(out.ThresholdHu, math.Round(s.denseHu)), s.soft, max(out.NoiseHu, measured.Rounded(s.noise, 1))
	out.Heads = append(out.Heads, s.Where(s.head))
	up := levelOf(pelvis.Heads, pelvis.Spines)
	out.Iliopsoas.AboveHeadsMm = measured.Rounded(up, 0)
	if side == 0 {
		out.Iliopsoas.Right = s.muscle(up)
	} else {
		out.Iliopsoas.Left = s.muscle(up)
	}
	return ctx.Err()
}

// rank puts the kinds worth a look first.
var rank = map[string]int{KindCalcification: 0, KindAtBone: 1, KindVascular: 2, KindPhlebolith: 3}

func (out *Entheses) finish() {
	slices.SortStableFunc(out.Foci, func(a, b Focus) int {
		return cmp.Or(cmp.Compare(rank[a.Kind], rank[b.Kind]), cmp.Compare(b.Confidence, a.Confidence), cmp.Compare(b.VolumeMm3.Value, a.VolumeMm3.Value))
	})
	m := &out.Iliopsoas
	m.AreaDifference = between(m.Right.AreaCm2, m.Left.AreaCm2, 1, out.Options.Factor)
	m.DensityDifference = between(m.Right.MeanHu, m.Left.MeanHu, 0, out.Options.Factor)
	missing := 0
	for i := range out.Sites {
		if !out.Sites[i].Assessed {
			missing++
		}
	}
	if out.Status = StatusAssessed; missing > 0 {
		out.Status = StatusPartly
	}
	out.Statement, out.Assessed = statements[out.Status], assessed()
	out.review()
	out.warn(missing)
}

// review lists the calcifications in soft tissue and the outgrowths of bone.
func (out *Entheses) review() {
	for i := range out.Foci {
		f := &out.Foci[i]
		if f.Kind != KindCalcification && f.Kind != KindAtBone {
			continue
		}
		out.PlacesToReview = append(out.PlacesToReview, PlaceToReview{
			Kind: f.Kind, Site: f.Site, Side: f.Side, Centre: f.Centre, Reasons: f.Reasons, Confidence: f.Confidence,
			Measurements: map[string]Value{MeasureLongest: f.DiametersMm[0], MeasureVolume: f.VolumeMm3, MeasureMeanHu: f.MeanHu, MeasureDistance: f.DistanceToBoneMm},
		})
	}
}

func (out *Entheses) warn(missing int) {
	say := func(holds bool, format string, args ...any) {
		if holds {
			out.Warnings = append(out.Warnings, fmt.Sprintf(format, args...))
		}
	}
	say(missing > 0, "%d of %d sites were not assessed. No focus is listed there, whether there is one or not.", missing, len(out.Sites))
	say(out.SliceMm > thinSliceMm, "Slices of %.1f mm hide foci smaller than that and join close ones with the bone.", out.SliceMm)
	switch {
	case out.ContrastAgent == nil:
		say(true, "The scan does not state whether contrast agent was given. Only foci above %.0f HU were looked for, so that filled vessels do not count.", out.ThresholdHu)
	case *out.ContrastAgent:
		say(true, "The scan was made with contrast agent. Only foci above %.0f HU were looked for, so that filled vessels do not count, and fainter calcium is missed.", out.ThresholdHu)
	}
	say(out.BowelContent > 0, "%d dense objects beside gas were left out as content of the bowel.", out.BowelContent)
}

var statements = map[string]string{
	StatusAssessed:      "All listed attachment sites were searched for calcium. This says nothing about tears or inflammation of tendons, which CT does not show.",
	StatusPartly:        "Only a part of the attachment sites was searched for calcium; the list of sites says which. This says nothing about tears or inflammation of tendons, which CT does not show.",
	StatusNotAssessable: "The attachment sites cannot be judged in this scan; the reasons are listed.",
}

func assessed() []string {
	return []string{
		"dense foci near the listed attachment sites and along the iliopsoas tendon", "their size, density and distance to the bone",
		"thin outgrowths of the bone at these sites", "area and density of both iliopsoas muscles at one level",
	}
}

func notAssessed() []string {
	return []string{
		"tears and inflammation of tendons and bursae, for which CT is no test", "tendons without calcium", "the back of the iliac crest and the sacrum", "tendons of the knee, foot and shoulder",
	}
}

func limits() []string {
	return []string{
		"A list without foci does not mean that the tendons are healthy.",
		"A focus near a site can also lie in a bursa, a muscle, a vessel or the capsule of the hip joint.",
		"Dense tissue inside the outline of a bone, or 30 mm long or longer and running along a bone, is taken for bone and not listed.",
		"Calcium that touches the bone looks like an outgrowth of the bone, and an outgrowth looks like calcium that touches it.",
		"The sites are found by their usual position against the femoral head. They were not validated in patients.",
		"The confidences are those of the algorithm. They are no probabilities.",
	}
}

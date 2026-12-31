package appendix

import (
	"context"
	"fmt"

	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
)

const (
	// leastFat is the part of the surroundings that must be fat for a thin tube to
	// stand out.
	leastFat = 0.2
	// endsNearMm is how close to the end of the scan the caecum may reach.
	endsNearMm = 25
	// thinSliceMm is up to which slice the tube shows in several slices, whichever
	// way it runs.
	thinSliceMm = 2
)

// corners enclose what is read around the lowest place of the caecum.
func corners(at Vec) (low, high Vec) {
	return Vec{at[0] - aroundMm, at[1] - aroundMm, at[2] - aroundMm}, Vec{at[0] + aroundMm, at[1] + aroundMm, at[2] + aboveMm}
}

// Bytes is about the memory Analyse needs at most for a series, without the
// voxels Reader holds itself. For a series that is no volume, or without bowel in
// the lower right, it is 0.
func Bytes(in Input) int64 {
	g, err := trunk.NewGeometry(in.Series)
	if err != nil {
		return 0
	}
	return in.bytes(g, in.seeds(in.middleOf(g)))
}

func (in *Input) bytes(g *trunk.Geometry, all []seed) int64 {
	if len(all) == 0 {
		return 0
	}
	low, high := around(all, in.middleOf(g))
	return closeup.Bytes(g, low, high, coarseMm, bytesPerCell) + closeup.MostBytes(g, 2*aroundMm, 2*aroundMm, aroundMm+aboveMm, cellMm, bytesPerCell)
}

// Analyse looks for the appendix. The error is a *trunk.Refusal for a series that
// is no CT volume or needs too much memory, wraps ErrOptions for options out of
// range, and is that of ctx after a cancellation. Whatever else keeps the appendix
// from being judged is in the result.
func Analyse(ctx context.Context, in Input, opts Options) (*Appendix, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	g, err := trunk.NewGeometry(in.Series)
	if err != nil {
		return nil, err
	}
	out := newAppendix(&in, g, opts)
	middle := in.middleOf(g)
	all := in.seeds(middle)
	if need := in.bytes(g, all); need > opts.MaxBytes {
		return nil, trunk.RefuseSize(need, opts.MaxBytes)
	}
	c, err := in.findCaecum(ctx, g, all, middle)
	if err != nil {
		return nil, fmt.Errorf("appendix: %w", err)
	}
	if c == nil {
		out.because(ReasonNoCaecum, "The caecum was not found: only bowel with gas, or with stool that holds gas, can be followed.")
	} else {
		out.Caecum = &Caecum{Lowest: Place{Voxel: g.Voxel(c.lowest), Mm: c.lowest}, Basis: c.basis, ContentMl: round2(c.ml)}
	}
	if out.SliceMm > opts.MaxSliceMm+0.01 || out.InPlaneMm > opts.MaxInPlaneMm {
		out.because(ReasonCoarse, "Voxels of %.1f mm in the slice and %.1f mm across the slices are too coarse for a tube of a few millimetres; the limits are %.1f and %.1f mm.",
			out.InPlaneMm, out.SliceMm, opts.MaxInPlaneMm, opts.MaxSliceMm)
	}
	if len(out.Reasons) == 0 {
		if err := out.search(ctx, &in, g, c); err != nil {
			return nil, err
		}
	}
	out.conclude()
	out.review()
	return out, ctx.Err()
}

func newAppendix(in *Input, g *trunk.Geometry, opts Options) *Appendix {
	return &Appendix{
		Status: StatusNotAssessable, Reasons: []Reason{}, Checks: []Check{}, PlacesToReview: []PlaceToReview{}, DenseContent: []DenseContent{},
		Centreline: []Station{}, Assessed: []string{}, NotAssessed: notAssessed(), Warnings: []string{}, Limits: limits(),
		Wall: Wall{Reason: WallNotFound}, Fat: Fat{Reason: "no structure was found to look around"},
		FreeFluid: FreeFluid{Pockets: []FluidPocket{}, Statement: statementFluidNo}, Position: Position{Reason: "no structure was found"},
		SliceMm: round2(closeup.SliceMm(in.Series, g)), InPlaneMm: round2(max(trunk.Length(g.Steps[1]), trunk.Length(g.Steps[2]))),
		ContrastAgent: in.ContrastAgent, Options: opts,
	}
}

func (out *Appendix) because(code, format string, args ...any) {
	out.Reasons = append(out.Reasons, Reason{code, fmt.Sprintf(format, args...)})
}

// search looks around the caecum and measures what it finds.
func (out *Appendix) search(ctx context.Context, in *Input, g *trunk.Geometry, c *caecum) error {
	low, high := corners(c.lowest)
	view, err := closeup.New(ctx, in.Series, g, low, high, cellMm)
	if err != nil {
		return fmt.Errorf("appendix: %w", err)
	}
	s := &scene{
		View: view, caecum: c, fat: in.Bowel.FatHu, soft: in.Bowel.SoftTissueHu, middle: (in.Bowel.FatHu + in.Bowel.SoftTissueHu) / 2,
		denseHu: out.Options.DenseHu, maxDiameterMm: out.Options.MaxDiameterMm,
	}
	s.noise = s.NoiseHu(s.middle, s.soft+vesselHu)
	s.part()
	out.limitsOf(s)
	if err := ctx.Err(); err != nil {
		return err
	}
	found := s.best()
	if found == nil {
		out.Status = StatusNotFound
		return ctx.Err()
	}
	out.Status, out.Confidence, out.Checks = found.status(), found.share, found.checks
	out.OtherCandidates = found.rivals
	if len(out.Reasons) > 0 {
		out.Status = StatusUncertain
	}
	s.measure(found, out)
	tube := s.tubeCells(found)
	s.denseObjects(tube, out)
	away := s.Grid.Distances(tube, false)
	out.Fat = s.fatAround(away, in.Bowel.Fat.ReferenceHu)
	out.FreeFluid = s.freeFluid(away)
	inlet, known := in.inletMm()
	out.Position = s.position(out, inlet, known)
	return ctx.Err()
}

// limitsOf lists what makes this scan a weak base for an answer.
func (out *Appendix) limitsOf(s *scene) {
	out.Caecum.FatShare = round2(s.fatShare())
	if out.Caecum.FatShare < leastFat {
		out.because(ReasonLittleFat, "Only %.0f %% of the surroundings of the caecum is fat. A thin tube does not stand out against bowel and muscle that touch it.", 100*out.Caecum.FatShare)
	}
	if low, _ := s.Ends(); s.caecum.lowest[2]-low[2] < endsNearMm {
		out.because(ReasonScanEnds, "The scan ends %.0f mm below the caecum, so a part of the region is missing.", s.caecum.lowest[2]-low[2])
	}
	switch {
	case out.ContrastAgent == nil:
		out.because(ReasonContrastSilent, "The scan does not state whether contrast agent was given. Without it the appendix is hard to tell from vessels and collapsed bowel.")
	case !*out.ContrastAgent:
		out.because(ReasonNoContrast, "The scan was made without contrast agent. The appendix is then hard to tell from vessels and collapsed bowel.")
	}
}

// conclude turns "not found" into "not assessable" when something in the scan may
// hide the structure, and says the status in words.
func (out *Appendix) conclude() {
	if out.Status == StatusNotFound && len(out.Reasons) > 0 {
		out.Status = StatusNotAssessable
	}
	out.Statement = statements[out.Status]
	if out.Status == StatusFound || out.Status == StatusUncertain {
		out.Assessed = assessed()
		out.warn()
	}
}

var statements = map[string]string{
	StatusFound:         "A thin tube leaves the caecum and ends blind, as the appendix does. The measurements are about this tube. They do not say whether it is healthy.",
	StatusUncertain:     "A thin tube near the caecum may be the appendix, but also a vessel or a collapsed loop of bowel. A clinician has to look at it before the measurements are used.",
	StatusNotFound:      "No tube like the appendix was found around the caecum, although the scan would show one a few millimetres wide. That does not mean that it is missing or normal.",
	StatusNotAssessable: "The appendix cannot be judged in this scan; the reasons are listed. That does not mean that it is missing or normal.",
}

func assessed() []string {
	return []string{
		"outer diameter and course of the tube", "content of the lumen by its density", "dense objects in the lumen",
		"density of the fat close to the tube", "pockets of fluid without a wall within 30 mm",
	}
}

func notAssessed() []string {
	return []string{
		"inflammation, tumours and perforation, for which these measurements are no test", "enhancement of the wall by contrast agent", "lymph nodes",
		"an appendix far from the caecum or wider than the largest diameter that is followed",
	}
}

func limits() []string {
	return []string{
		"No result of this analysis means that the appendix is healthy.",
		"The caecum is known only when the bowel analysis could follow it. If it took another loop for the caecum, the search was in the wrong place.",
		"Small vessels, a collapsed end of the small bowel and an ovary can look like a part of the appendix.",
		"Where the tube touches bowel or muscle its edge is not seen, and its end can be missed.",
		"The checks behind the confidence were chosen for how clearly a tube shows. They were not validated in patients.",
	}
}

func (out *Appendix) warn() {
	say := func(holds bool, format string, args ...any) {
		if holds {
			out.Warnings = append(out.Warnings, fmt.Sprintf(format, args...))
		}
	}
	say(out.SliceMm > thinSliceMm, "Slices of %.1f mm are thick for a tube of a few millimetres. Diameter and wall are less certain where it runs across them.", out.SliceMm)
	say(out.OtherCandidates > 0, "%d other thin tubes near the caecum look about as much like an appendix. The one that fits best is measured.", out.OtherCandidates)
	say(out.LargestDiameterMm == nil, "Nowhere is enough of the edge of the tube against fat to measure its diameter.")
	for _, r := range out.Reasons {
		out.Warnings = append(out.Warnings, r.Text)
	}
}

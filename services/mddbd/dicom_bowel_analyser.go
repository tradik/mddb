package main

import (
	"context"
	"slices"

	"mddb/internal/bowel"
	json "mddb/internal/jsonx"
	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/wall"
)

// What the analysis of the bowel gets, and what is kept of it.

const (
	// dicomMaskOfBowel is the method of the masks.
	dicomMaskOfBowel = "bowelAnalysis"

	// The last parts of the keys of the masks, and in their metadata what they
	// show. The mask of a segment shows its class.
	bowelPartGas     = "bowel gas"
	bowelPartOutside = "gas outside bowel"
	bowelPartPouches = "bowel outpouchings"
)

// analyseBowel is a variable only so that a test need not draw a large scan.
var analyseBowel = bowel.Analyse

// dicomBowelAnalyser fills in known. store asks for the masks, which take time and
// memory to make.
func dicomBowelAnalyser(options bowel.Options, store bool, known *dicomBowelKnown) dicomAnalyser[bowel.Bowel] {
	return dicomAnalyser[bowel.Bowel]{
		kind: dicomAnalysisBowel, options: options,
		prepare: func(ctx context.Context, in *dicomAnalysisInput) error {
			in.useSpine()
			in.wall = in.useWall()
			known.SpineUsed, known.WallUsed = in.spine != nil, in.wall != nil
			var err error
			in.organs, known.OrgansUsed, err = in.useOrgans(ctx)
			return err
		},
		// The bound is for all of the scan and the package counts the trunk only, so
		// it may fit where the bound does not (measureOnce).
		bytes: func(in *dicomAnalysisInput) int64 {
			bytes := bowel.Bytes(in.volume)
			if store {
				bytes = max(bytes, dicomMaskBatchBytes)
			}
			return bytes
		},
		reduced: func(r *bowel.Bowel) dicomReducedFields {
			return dicomReducedFields{&r.ReducedResolution, &r.Warnings, "Small bubbles of gas and small outpouchings may be missed."}
		},
		run: func(ctx context.Context, in *dicomAnalysisInput) (*bowel.Bowel, []*dicomNewMask, error) {
			o := options
			o.MaxBytes = in.maxBytes
			result, err := analyseBowel(ctx, bowel.Input{
				Series: in.volume, PatientPosition: in.meta.text(dicomMetaPosition), Spine: in.spine, Wall: in.wall,
				Liver: in.organs[locate.Liver], Spleen: in.organs[locate.Spleen], LeftKidney: in.organs[locate.LeftKidney], RightKidney: in.organs[locate.RightKidney],
			}, o)
			if err != nil {
				return nil, nil, err
			}
			var masks []*dicomNewMask
			if store {
				if masks, err = bowelParts(result); err != nil {
					return nil, nil, err
				}
			}
			// Without the cells the masks are made from, as it is stored.
			kept := &bowel.Bowel{}
			data, err := json.Marshal(result)
			if err == nil {
				err = json.Unmarshal(data, kept)
			}
			if in.wall != nil {
				in.kept = append(in.kept, kept.StomaLike) // places of another result, in its voxels
			}
			return kept, masks, err
		},
	}
}

// bowelParts makes the masks. The memory of the analysis is free by then, and
// masks beyond a batch of an import are refused.
func bowelParts(b *bowel.Bowel) ([]*dicomNewMask, error) {
	gas := b.GasMask()
	dims, bytes := gas.Dims(), segment.MaskBytes(gas.Dims())
	for i := range b.Segments {
		box := b.Segments[i].Box.Slices
		dims.Slices = max(1, box.End-box.Start)
		if bytes += segment.MaskBytes(dims); bytes > dicomMaskBatchBytes {
			return nil, errDicomPartsTooLarge
		}
	}
	part := func(label, name, shows string, mask *segment.Mask) *dicomNewMask {
		return newDicomPart(dicomMaskOfBowel, label, name, mask, dicomAnalysedPart{Part: shows})
	}
	out := []*dicomNewMask{
		part("Gas in the bowel", bowelPartGas, "gas", gas),
		part("Gas outside bowel", bowelPartOutside, "gasOutsideBowel", b.OutsideGasMask()),
		part("Outpouchings", bowelPartPouches, "outpouchings", b.OutpouchingMask()),
	}
	for i := range b.Segments {
		s := &b.Segments[i]
		out = append(out, part(sentenceStart(bowelClassLabels[s.Class])+", "+bowelPartSegment(s.ID), bowelPartSegment(s.ID), s.Class, b.SegmentMask(s.ID)))
	}
	return out, nil
}

// useWall takes the result of the wall there is.
func (in *dicomAnalysisInput) useWall() *wall.Wall {
	found, options := in.s.latestAnalysis(in.collection, in.series, dicomAnalysisWall)
	if found == nil {
		return nil
	}
	in.more = append(in.more, "wall", options)
	return found.(*wall.Wall)
}

// useOrgans takes the masks of the organs that help an analysis, and names them. One
// that a clinician rejected, or that cannot be used, is left out.
func (in *dicomAnalysisInput) useOrgans(ctx context.Context) (map[locate.Organ]*segment.Mask, []string, error) {
	used := []string{}
	masks, err := in.s.dicomMasksOf(in.collection, in.series.key)
	if err != nil {
		return nil, used, err
	}
	out := map[locate.Organ]*segment.Mask{}
	for _, info := range reportedMasks(notRejected(masks), &dicomDecisions{}) {
		organ := locate.Organ(dicomOrganOf("", &info))
		if !slices.Contains([]locate.Organ{locate.Liver, locate.Spleen, locate.LeftKidney, locate.RightKidney}, organ) {
			continue
		}
		if mask, err := in.s.loadDicomMask(ctx, in.collection, info.Key); err == nil {
			out[organ] = mask.Mask
			used = append(used, string(organ))
			in.more = append(in.more, info.Key, info.bits)
		}
	}
	return out, used, ctx.Err()
}

func notRejected(masks []dicomMaskInfo) []dicomMaskInfo {
	var out []dicomMaskInfo
	for i := range masks {
		if masks[i].ReviewStatus != dicomReviewRejected {
			out = append(out, masks[i])
		}
	}
	return out
}

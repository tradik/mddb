package main

import (
	"context"
	"fmt"

	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/vessels"
)

// What the analysis of the vessels gets, and what is kept of it.

const (
	dicomAnalysisVessels = "vessels"

	// dicomMaskOfVessels is the method of the masks.
	dicomMaskOfVessels = "vesselsAnalysis"

	// What the masks beside those of the systems show.
	vesselsCava    = "cava"
	vesselsCalcium = "calcium"
)

// vesselsPart is the last part of the key of a mask.
func vesselsPart(shows string) string { return "vessels " + shows }

func vesselsPlacePart(place int) string { return fmt.Sprintf("vessels place %d", place+1) }

// analyseVessels is a variable only so that a test need not draw a large scan.
var analyseVessels = vessels.Analyse

// dicomVesselsAnalyser fills in known. The aorta is measured again by the package:
// a kept result of the aorta has no mask, from which every branch is followed.
func dicomVesselsAnalyser(options vessels.Options, known *dicomVesselsKnown) dicomAnalyser[vessels.Vessels] {
	return dicomAnalyser[vessels.Vessels]{
		kind: dicomAnalysisVessels, options: options,
		prepare: func(ctx context.Context, in *dicomAnalysisInput) error {
			in.useSpine()
			var err error
			in.organs, known.OrgansUsed, err = in.useOrgans(ctx)
			known.SpineUsed = in.spine != nil
			return err
		},
		// There is no reduced: the branches to the organs are a few voxels wide, and
		// in larger voxels their widths and narrowings would be wrong.
		bytes: func(in *dicomAnalysisInput) int64 {
			return vessels.Bytes(in.volume)
		},
		run: func(ctx context.Context, in *dicomAnalysisInput) (*vessels.Vessels, []*dicomNewMask, error) {
			o := options
			o.MaxBytes = in.maxBytes
			result, err := analyseVessels(ctx, vessels.Input{Series: in.volume, Spine: in.spine, Organs: vessels.Organs{
				LeftKidney: in.organs[locate.LeftKidney], RightKidney: in.organs[locate.RightKidney], Liver: in.organs[locate.Liver], Spleen: in.organs[locate.Spleen],
			}}, o)
			if err != nil {
				return nil, nil, err
			}
			masks := vesselsParts(result)
			return result, masks, partsFit(masks)
		},
	}
}

// vesselsParts takes the masks out of a result.
func vesselsParts(v *vessels.Vessels) []*dicomNewMask {
	var out []*dicomNewMask
	add := func(label, name, shows string, mask **segment.Mask) {
		out = append(out, newDicomPart(dicomMaskOfVessels, label, name, *mask, dicomAnalysedPart{Part: shows}))
		*mask = nil
	}
	for i := range v.Systems {
		s := &v.Systems[i]
		add(sentenceStart(labelled(vesselSystemLabels, s.System)), vesselsPart(s.System), s.System, &s.Mask)
	}
	if v.VenaCava != nil {
		add("Vena cava", vesselsPart(vesselsCava), "venaCava", &v.VenaCava.Mask)
	}
	add("Calcium in the walls of vessels", vesselsPart(vesselsCalcium), vesselsCalcium, &v.CalciumMask)
	for i := range v.PlacesToReview {
		p := &v.PlacesToReview[i]
		add(sentenceStart(joinWords(labelled(vesselKindLabels, p.Kind), vesselWords(p.Name))), vesselsPlacePart(i), p.Kind, &p.Mask)
	}
	v.Aorta = nil
	return out
}

// partsFit refuses masks that take more memory than a batch of an import.
func partsFit(parts []*dicomNewMask) error {
	var bytes int64
	for _, n := range parts {
		if n.mask == nil {
			continue
		}
		dims := n.mask.Dims()
		if box, ok := n.mask.Bounds(); ok {
			dims.Slices = box.Slices.End - box.Slices.Start
			bytes += segment.MaskBytes(dims)
		}
	}
	if bytes > dicomMaskBatchBytes {
		return errDicomPartsTooLarge
	}
	return nil
}

// storedPartKeys gives the key of the mask an analysis stored under a name, empty
// for none.
func storedPartKeys(seriesKey string, masks []dicomStoredPart) func(name string) string {
	stored := map[string]bool{}
	for _, m := range masks {
		stored[m.key] = true
	}
	return func(name string) string {
		if key := dicomMaskKey(seriesKey, dicomMaskSlug(dicomAnalysisSlug+name)); stored[key] {
			return key
		}
		return ""
	}
}

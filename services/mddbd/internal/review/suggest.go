package review

import (
	"fmt"
	"math"
	"mddb/internal/stats"
)

// Suggestion is what a focus may be, for a clinician to confirm or reject.
type Suggestion struct {
	// Kind is one of the Suggest constants.
	Kind string
	// Confidence is 0 to MaxConfidence. It says how clearly the focus meets the
	// rules, and is no probability of a finding.
	Confidence float64
	Reasons    []string
}

// The kinds of a suggestion.
const (
	SuggestStone         = "possibleStone"
	SuggestBladderStone  = "possibleBladderStone"
	SuggestVessel        = "vesselCalcification"
	SuggestParenchyma    = "parenchymalCalcification"
	SuggestUndetermined  = "undetermined"
	MaxConfidence        = 0.9
	elongated            = 1.9 // longest diameter over that of a ball of the same volume
	stoneHU              = 200
	lowDensityHU         = 400
	highDensityHU        = 1000
	enoughVoxels         = 12
	confidentAboveMiddle = 250
)

// The density bands, by CoreHU.
const (
	BandLow          = "lowDensity"
	BandIntermediate = "intermediate"
	BandHigh         = "highDensity"
)

func band(core float64) string {
	switch {
	case core < lowDensityHU:
		return BandLow
	case core <= highDensityHU:
		return BandIntermediate
	}
	return BandHigh
}

// suggest applies the rules in the order a reader would check them: where the
// focus lies, whether it is dense enough, and its shape.
func (s *Structure) suggest(f *DenseFocus) Suggestion {
	long := f.MaxDiameterMm / (2 * math.Cbrt(3*f.VolumeMm3/(4*math.Pi)))
	compact, calcium := long < elongated, f.MaxHU >= stoneHU
	g := Suggestion{Kind: SuggestUndetermined}
	certain := 1.0
	say := func(factor float64, reason string) { certain, g.Reasons = certain*factor, append(g.Reasons, reason) }
	switch f.Position.Region {
	case RegionLumen:
		if s.kind == Bladder {
			g.Kind = SuggestBladderStone
			say(0.8, "it lies in the urinary bladder or its wall, where the end of a ureter lies too")
			break
		}
		g.Kind = SuggestStone
		say(1, "it lies in the gallbladder or its wall")
	case RegionCollectingSystem:
		g.Kind = SuggestStone
		say(1, "it lies in or next to the collecting system")
	case RegionHilum:
		g.Kind = SuggestVessel
		say(0.6, "it lies at the hilum, where the renal vessels and the start of the ureter are close together")
	case RegionParenchyma:
		if s.kind == Pancreas {
			g.Kind = SuggestParenchyma
			say(0.6, "it lies in the pancreas or at its surface, where the splenic artery runs, whose wall can hold calcium")
			break
		}
		if f.Position.toHollow <= calyxMm {
			g.Kind = SuggestStone
			say(0.7, fmt.Sprintf("it lies in the tissue %.0f mm from the hollow of the kidney, where a calyx can end", f.Position.toHollow))
			break
		}
		g.Kind = SuggestParenchyma
		say(0.8, "it is surrounded by the tissue of the kidney, away from the collecting system")
	default:
		say(0.5, "the collecting system was not recognised, so the place says little")
	}
	switch {
	case !calcium:
		g.Kind = SuggestUndetermined
		say(0.5, fmt.Sprintf("its highest value is below %d HU", stoneHU))
	case compact:
		say(1, "it is compact and as dense as calcium")
	default:
		say(0.7, "it is elongated and as dense as calcium")
	}
	switch {
	case !compact && (g.Kind == SuggestStone || g.Kind == SuggestBladderStone):
		g.Kind = SuggestUndetermined
	case compact && g.Kind == SuggestVessel && f.CoreHU >= lowDensityHU:
		g.Kind = SuggestUndetermined
		say(0.8, "its density and shape fit a stone as well as a calcified vessel wall")
	}
	slice, _, _ := s.frame.Spacing()
	if f.Bounds.Slices.End-f.Bounds.Slices.Start == 1 {
		say(0.6, fmt.Sprintf("it is seen in a single slice, %.3g mm from the next", slice))
	}
	if f.Voxels < enoughVoxels {
		say(0.4+0.6*float64(f.Voxels)/enoughVoxels, fmt.Sprintf("it consists of only %d voxels", f.Voxels))
	}
	clarity := min(1, 0.4+0.6*(f.MaxHU-s.Density.Median)/(confidentAboveMiddle+stoneHU))
	g.Confidence = stats.Rounded(MaxConfidence*certain*max(0, clarity), 2)
	return g
}

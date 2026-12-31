package main

import (
	"math"

	json "mddb/internal/jsonx"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// The short forms of the analyses for a language model: what was measured, what
// is marked and what limits it, without outlines, planes and profiles. A tool
// adds the whole result on request.

// dicomMark is a measurement marked for a person to look at.
type dicomMark struct {
	Kind        string    `json:"kind"`
	Measurement string    `json:"measurement"`
	Value       float64   `json:"value"`
	Unit        string    `json:"unit"`
	Comparison  *float64  `json:"comparison,omitempty"`
	Threshold   float64   `json:"threshold"`
	Reason      string    `json:"reason"`
	Centre      dicomSeed `json:"centre"`
}

// dicomLevelMark is a mark at a level of the spine.
type dicomLevelMark struct {
	Label string `json:"label"`
	dicomMark
}

// dicomDifference is a measurement at two dates.
type dicomDifference struct {
	Measurement string  `json:"measurement"`
	Unit        string  `json:"unit"`
	Before      float64 `json:"before"`
	After       float64 `json:"after"`
	Change      float64 `json:"change"`
}

// dicomPairBrief is the short form of a comparison.
type dicomPairBrief[Whole, Change any] struct {
	MatchedBy string   `json:"matchedBy"`
	Warnings  []string `json:"warnings"`
	// Overall are the changes of the whole aorta, or of the build of the body.
	Overall []Whole `json:"overall"`
	// ChangesToReview reach the threshold.
	ChangesToReview []Change `json:"changesToReview"`
}

// dicomNearestVoxel is the voxel a place lies in.
func dicomNearestVoxel(p segment.Point) dicomSeed {
	return dicomSeed{int(math.Round(p.Slice)), int(math.Round(p.Row)), int(math.Round(p.Column))}
}

// wholeResult is a result as an object, for the field full of a tool.
func wholeResult(v any) map[string]any {
	data, _ := json.Marshal(v) // numbers and strings: always encodes
	out := map[string]any{}
	_ = json.Unmarshal(data, &out)
	return out
}

type dicomSpineBrief struct {
	LabelsCertain  bool                 `json:"labelsCertain"`
	LabelBasis     string               `json:"labelBasis"`
	Confidence     float64              `json:"confidence"`
	SliceMm        float64              `json:"sliceMm"`
	Warnings       []string             `json:"warnings"`
	Vertebrae      []dicomVertebraBrief `json:"vertebrae"`
	Discs          []dicomDiscBrief     `json:"discs"`
	Alignments     []spine.Alignment    `json:"alignments"`
	Curvatures     []spine.Curvature    `json:"curvatures"`
	LevelsToReview []dicomLevelMark     `json:"levelsToReview"`
}

type dicomVertebraBrief struct {
	Level            int           `json:"level"`
	Label            string        `json:"label"`
	Centre           dicomSeed     `json:"centre"`
	Heights          spine.Heights `json:"heights"`
	WedgeRatio       float64       `json:"wedgeRatio"`
	BiconcavityRatio float64       `json:"biconcavityRatio"`
	HeightRatio      float64       `json:"heightRatio"`
	TrabecularHu     *float64      `json:"trabecularHu,omitempty"`
	CanalMm          *float64      `json:"canalMm,omitempty"`
	Metal            bool          `json:"metal"`
}

type dicomDiscBrief struct {
	Label        string        `json:"label"`
	Heights      spine.Heights `json:"heights"`
	HeightRatio  float64       `json:"heightRatio"`
	WedgeDegrees float64       `json:"wedgeDegrees"`
	MeanHu       float64       `json:"meanHu"`
	GasMl        float64       `json:"gasMl"`
}

func newDicomSpineBrief(s *spine.Spine) dicomSpineBrief {
	b := dicomSpineBrief{
		LabelsCertain: s.LabelsCertain, LabelBasis: s.LabelBasis, Confidence: s.Confidence, SliceMm: s.SliceMm, Warnings: s.Warnings,
		Alignments: s.Alignments, Curvatures: s.Curvatures,
		Vertebrae: make([]dicomVertebraBrief, len(s.Vertebrae)), Discs: make([]dicomDiscBrief, len(s.Discs)), LevelsToReview: make([]dicomLevelMark, len(s.LevelsToReview)),
	}
	for i := range s.Vertebrae {
		v := &s.Vertebrae[i]
		b.Vertebrae[i] = dicomVertebraBrief{
			v.Level, v.Label, dicomNearestVoxel(v.Centre.Voxel), v.Heights, v.WedgeRatio, v.BiconcavityRatio, v.HeightRatio, v.TrabecularHu, v.CanalMm, v.Metal,
		}
	}
	for i := range s.Discs {
		d := &s.Discs[i]
		b.Discs[i] = dicomDiscBrief{d.Label, d.Heights, d.HeightRatio, d.WedgeDegrees, d.MeanHu, d.GasMl}
	}
	for i := range s.LevelsToReview {
		r := &s.LevelsToReview[i]
		b.LevelsToReview[i] = dicomLevelMark{r.Label, dicomMark{
			r.Kind, r.Measurement, r.Value, r.Unit, r.Comparison, r.Threshold, r.Reason, dicomNearestVoxel(r.Centre.Voxel),
		}}
	}
	return b
}

// dicomSpineChanges is the short form of a comparison of two spines.
type dicomSpineChanges struct {
	MatchedBy string   `json:"matchedBy"`
	Warnings  []string `json:"warnings"`
	// ChangesToReview reach the threshold.
	ChangesToReview []dicomSpineChange `json:"changesToReview"`
}

type dicomSpineChange struct {
	Label string `json:"label"`
	dicomDifference
	Threshold float64 `json:"threshold"`
}

func briefSpineChanges(c *spine.Comparison) dicomSpineChanges {
	b := dicomSpineChanges{c.MatchedBy, c.Warnings, make([]dicomSpineChange, len(c.ChangesToReview))}
	for i := range c.ChangesToReview {
		v := &c.ChangesToReview[i]
		b.ChangesToReview[i] = dicomSpineChange{v.Label, dicomDifference{v.Measurement, v.Unit, v.Before, v.After, v.Change}, v.Threshold}
	}
	return b
}

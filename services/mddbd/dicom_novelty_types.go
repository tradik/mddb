package main

import (
	"math"
	"slices"

	"mddb/internal/novelty"
	"mddb/internal/register"
	"mddb/internal/stats"
)

// The part of a review that compares small cubes of a structure by vectors: its
// request, and its part of the answer.

// The sets of cubes a structure is compared with.
const (
	noveltySelf          = "self"
	noveltyPrior         = "prior"
	noveltyContralateral = "contralateral"
	noveltyReference     = "reference"
)

var dicomNoveltySets = []string{noveltySelf, noveltyPrior, noveltyContralateral, noveltyReference}

const (
	dicomNoveltyMinZ = 5
	// dicomNoveltySimilar is how many similar places are listed.
	dicomNoveltySimilar = 10
	// dicomNoveltyMaxMasks bounds the masks of others in the reference set,
	// dicomNoveltyMaxPriors the earlier dates.
	dicomNoveltyMaxMasks  = 20
	dicomNoveltyMaxPriors = 3
)

// dicomNoveltyRequest says what to compare with.
type dicomNoveltyRequest struct {
	// Sets are some of dicomNoveltySets; default all that there are.
	Sets []string `json:"sets,omitempty"`
	MinZ *float64 `json:"minZ,omitempty"`
	// ReferenceCollection holds studies of others, for the set reference.
	ReferenceCollection string `json:"referenceCollection,omitempty"`
	// MatchDemographics keeps masks of patients of the other sex or of a distant
	// age out of the set reference; default true.
	MatchDemographics *bool `json:"matchDemographics,omitempty"`
	// SimilarTo asks for the places that are most like this voxel's.
	SimilarTo *dicomSeed `json:"similarTo,omitempty"`
	// Space is builtin, the default, for the vectors the server makes of the
	// pixels, or segmenter for those the model gave with the mask.
	Space string `json:"space,omitempty"`
}

func (n *dicomNoveltyRequest) validate() error {
	if n == nil {
		return nil
	}
	for _, name := range n.Sets {
		if !slices.Contains(dicomNoveltySets, name) {
			return dicomInvalid("novelty.sets must be some of %v", dicomNoveltySets)
		}
	}
	if n.Space != "" && n.Space != dicomSourceBuiltin && n.Space != dicomSourceSegmenter {
		return dicomInvalid("novelty.space must be %s or %s", dicomSourceBuiltin, dicomSourceSegmenter)
	}
	if slices.Contains(n.Sets, noveltyReference) && n.ReferenceCollection == "" {
		return dicomInvalid("the set %s needs novelty.referenceCollection", noveltyReference)
	}
	return dicomReviewLimit{"novelty.minZ", &n.MinZ, dicomNoveltyMinZ, 2, 50}.check()
}

// wants reports whether a set was asked for.
func (n *dicomNoveltyRequest) wants(name string) bool {
	return slices.Contains(n.Sets, name) || len(n.Sets) == 0 && (name != noveltyReference || n.ReferenceCollection != "")
}

// dicomNovelty is what the comparison by vectors found.
type dicomNovelty struct {
	// DescriptorVersion is that of the vectors of the server. Space says which
	// vectors were compared: those of two spaces never are.
	DescriptorVersion int              `json:"descriptorVersion"`
	Space             dicomVectorSpace `json:"space"`
	CubeMm            float64          `json:"cubeMm"`
	StepMm            float64          `json:"stepMm"`
	MinZ              float64          `json:"minZ"`
	// Cubes is how many the structure has.
	Cubes int               `json:"cubes"`
	Sets  []dicomNoveltySet `json:"sets"`
	// Regions are unlike a set; one that more sets agree on comes first.
	Regions      []dicomNoveltyRegion `json:"regions"`
	RegionsTotal int                  `json:"regionsTotal"`
	Grid         dicomNoveltyGrid     `json:"grid"`
	// Similar are the places most like the voxel asked for.
	Similar []dicomNoveltyMatch `json:"similar,omitempty"`
}

// dicomNoveltySet is a set the structure was compared with.
type dicomNoveltySet struct {
	Name string `json:"name"`
	// ReferenceSize is the number of cubes in it.
	ReferenceSize int `json:"referenceSize"`
	// InsufficientReference: there is nothing to compare with, or too little,
	// for the reason in Reason. Such a set has no scores.
	InsufficientReference bool     `json:"insufficientReference"`
	Reason                string   `json:"reason,omitempty"`
	Masks                 []string `json:"masks"`
	// Demographics says how the set reference was narrowed; nil for others.
	Demographics *dicomNoveltyDemographics `json:"demographics,omitempty"`
	// ExpectedFalseMarkRate is the part of the cubes of the set itself that reach
	// minZ when each is compared with the rest of the set. The set self has none:
	// there is nothing independent to count.
	ExpectedFalseMarkRate *dicomFalseMarks `json:"expectedFalseMarkRate,omitempty"`
	// StructureDistances compare the structure as a whole with that of each mask,
	// where a model gave a vector for both.
	StructureDistances []dicomStructureDistance `json:"structureDistances,omitempty"`
}

// dicomStructureDistance is 0 for two equal vectors; it has no unit.
type dicomStructureDistance struct {
	MaskKey  string  `json:"maskKey"`
	Distance float64 `json:"distance"`
}

// How the set reference was narrowed by sex and age band.
const (
	noveltyFilterNone = "none"
	noveltyFilterBoth = "sexAndAgeBand"
)

// dicomNoveltyDemographics tells which filter was used. It holds no value of
// any patient.
type dicomNoveltyDemographics struct {
	Filter string `json:"filter"`
	// Reason says why there was no filter.
	Reason string `json:"reason,omitempty"`
	// LeftOut masks are of another sex or a distant age. Unknown ones are used
	// although their study does not state both.
	LeftOut int `json:"leftOut"`
	Unknown int `json:"unknown"`
}

// dicomNoveltyRegion is a connected group of cubes unlike a set.
type dicomNoveltyRegion struct {
	dicomPlaced

	VolumeMl float64 `json:"volumeMl"`
	// Score is the largest distance in robust standard deviations of those of
	// the whole structure.
	Score     float64  `json:"score"`
	FlaggedBy []string `json:"flaggedBy"`
	// Evidence is, for each of these sets, the place in it that is most like
	// the most unusual cube.
	Evidence []dicomNoveltyMatch `json:"evidence"`
	// Percentiles are, for the sets that have an expected rate, the part of their
	// own cubes with a lower score, in percent.
	Percentiles []dicomNoveltyPercentile `json:"percentiles"`
	// Density and Deviation are those of its voxels in the structure; absent when
	// it has none.
	Density   *stats.Density   `json:"density,omitempty"`
	Deviation *stats.Deviation `json:"deviation,omitempty"`
}

type dicomNoveltyPercentile struct {
	Set        string  `json:"set"`
	Percentile float64 `json:"percentile"`
	Of         int     `json:"of"`
}

// dicomNoveltyMatch is a cube of a set.
type dicomNoveltyMatch struct {
	Set        string `json:"set"`
	Collection string `json:"collection"`
	SeriesKey  string `json:"seriesKey"`
	MaskKey    string `json:"maskKey"`
	StudyDate  string `json:"studyDate"`
	// Centre and CentreMm are in the series of the match.
	Centre   dicomSeed    `json:"centre"`
	CentreMm register.Vec `json:"centreMm"`
	// Distance is that of the two vectors, 0 for equal ones.
	Distance float64 `json:"distance"`
}

// dicomNoveltyGrid places the scores of the sets in the patient.
type dicomNoveltyGrid struct {
	// OriginMm is the centre of the first place, in the axes of the patient in
	// the reviewed series.
	OriginMm   register.Vec `json:"originMm"`
	StepMm     float64      `json:"stepMm"`
	Dimensions [3]int       `json:"dimensions"`
	// ScoreSteps steps are one robust standard deviation.
	ScoreSteps int `json:"scoreSteps"`
	// Scores are base64 of one byte for every place, along x first, then y,
	// then z: 0 for none, else 1 plus the steps. The MCP tool leaves them out.
	Scores map[string][]byte `json:"scores,omitempty"`
}

func newDicomNoveltyGrid(set *novelty.Set) dicomNoveltyGrid {
	return dicomNoveltyGrid{
		OriginMm: dicomPoint(set.Origin), StepMm: set.StepMm(), Dimensions: set.Count, ScoreSteps: novelty.ScoreSteps, Scores: map[string][]byte{},
	}
}

// match describes a cube of these vectors.
func (v *dicomVectors) match(name string, patch int, distance float64) dicomNoveltyMatch {
	at := v.set.Centre(patch)
	centre, _ := v.frame.Nearest(at)
	return dicomNoveltyMatch{
		Set: name, Collection: v.collection, SeriesKey: v.mask.SeriesKey, MaskKey: v.mask.Key, StudyDate: v.mask.StudyDate,
		Centre: dicomSeed(centre), CentreMm: dicomPoint(at), Distance: roundTo(distance, 2),
	}
}

// placed describes a region of these vectors.
func (v *dicomVectors) placed(r *novelty.Region, laid *dicomAlignment) dicomPlaced {
	centre, _ := v.frame.Nearest(r.CentreMm)
	p := dicomPlaced{Centre: dicomSeed(centre), CentreMm: dicomPoint(r.CentreMm)}
	if laid != nil {
		p.ReferenceMm = new(dicomPoint(laid.toReference.Apply(r.CentreMm)))
	}
	s0, r0, c0 := v.frame.Voxel(r.Low)
	s1, r1, c1 := v.frame.Voxel(r.High)
	between := func(a, b float64, count int) dicomRange {
		return dicomRange{Start: max(0, int(math.Ceil(min(a, b)))), End: min(count, int(math.Floor(max(a, b)))+1)}
	}
	p.Bounds = dicomIndexBox{between(s0, s1, v.frame.Dims.Slices), between(r0, r1, v.frame.Dims.Rows), between(c0, c1, v.frame.Dims.Columns)}
	return p
}

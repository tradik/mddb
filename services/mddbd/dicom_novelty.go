package main

import (
	"context"
	"math"
	"net/http"
	"slices"

	"mddb/internal/novelty"
	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

// Comparing a structure by vectors within a review.

const (
	dicomCaveatNovelty = "A region found by vectors is unlike the cubes it was compared with: in density, in texture, or at a border. " +
		"Vessels, the hollow of a kidney and errors of the outline are such regions too."

	noveltyNone          = "there is no such mask"
	noveltyNotLaid       = "the masks of the dates cannot be laid on each other"
	noveltySmall         = "there are too few cubes to compare with"
	noveltyNoOther       = "the structure has no counterpart on the other side"
	noveltyFilterOff     = "the request switched it off"
	noveltyFilterUnknown = "the study does not state the sex and the age band"
	noveltyNoVectors     = "the masks of the dates have no vectors that can be compared with these"
	noveltyNoSubjects    = "the collection has no usable mask of this structure of another subject"
)

var errDicomNoveltyCollection = dicomErrorf(http.StatusForbidden, "no permission to read the reference collection")

// noveltyGroup is a set of the request with the masks it is made of.
type noveltyGroup struct {
	name       string
	vectors    []*dicomVectors
	references []novelty.Reference
	reason     string
	filter     *dicomNoveltyDemographics
	// usual are the scores of the cubes of the set, each compared with the rest.
	usual []float64
}

func (g *noveltyGroup) add(v *dicomVectors, r novelty.Reference) {
	r.Set = v.set
	g.vectors, g.references = append(g.vectors, v), append(g.references, r)
}

// mayCompareWith reports whether the caller may read a collection of studies of
// others; naming none is allowed.
func (s *Server) mayCompareWith(ctx context.Context, collection string) bool {
	return collection == "" || CollectionInTenant(TenantFromContext(ctx), collection) && s.mayDicom(ctx, ruleRead, collection)
}

// noveltyReview compares by vectors the structure of a review with the sets of
// its request.
func (s *Server) noveltyReview(ctx context.Context, q *dicomReviewRequest, own *dicomReviewed, dates []*dicomReviewDate, memory *dicomMemory) (*dicomNovelty, error) {
	if !s.mayCompareWith(ctx, q.Novelty.ReferenceCollection) {
		return nil, errDicomNoveltyCollection
	}
	mine, err := s.structureVectors(ctx, q.Collection, own.mask.Key, q.Novelty.Space, own.kind == review.Kidney, memory)
	if err != nil {
		return nil, err
	}
	out := &dicomNovelty{
		DescriptorVersion: novelty.Version, Space: mine.describeSpace(), CubeMm: mine.set.CubeMm(), StepMm: mine.set.StepMm(), MinZ: *q.Novelty.MinZ, Cubes: len(mine.set.Patches),
		Sets: []dicomNoveltySet{}, Regions: []dicomNoveltyRegion{}, Grid: newDicomNoveltyGrid(mine.set),
	}
	groups, err := s.noveltyGroups(ctx, q, mine, dates, memory)
	if err != nil {
		return nil, err
	}
	memory.release()
	s.keepVectors(mine)
	var scored []*noveltyGroup
	var scores []novelty.Score
	for _, g := range groups {
		set := s.noveltySet(g, mine)
		if set.InsufficientReference {
			out.Sets = append(out.Sets, set)
			continue
		}
		score, err := g.score(ctx, mine.set)
		if err != nil {
			return nil, err
		}
		if g.name != noveltySelf {
			if set.ExpectedFalseMarkRate, err = g.falseMarks(ctx, out.MinZ); err != nil {
				return nil, err
			}
		}
		out.Sets, scored, scores = append(out.Sets, set), append(scored, g), append(scores, score)
		out.Grid.Scores[g.name] = novelty.Quantised(mine.set, score)
	}
	out.addRegions(mine, scored, scores, q.laidOn(own))
	out.addSimilar(mine, scored, q.Novelty.SimilarTo)
	return out, s.measureRegions(ctx, q.Collection, own, out.Regions, memory)
}

// noveltySet describes the set of a group and keeps the vectors of its structures.
func (s *Server) noveltySet(g *noveltyGroup, mine *dicomVectors) dicomNoveltySet {
	set := dicomNoveltySet{Name: g.name, Reason: g.reason, Masks: []string{}, Demographics: g.filter}
	for _, v := range g.vectors {
		set.ReferenceSize += len(v.set.Patches)
		set.Masks = append(set.Masks, v.mask.Key)
		if v == mine {
			continue
		}
		if mm, ok := mine.set.WholeDistance(v.set); ok {
			set.StructureDistances = append(set.StructureDistances, dicomStructureDistance{v.mask.Key, roundTo(mm, 3)})
		}
		s.keepVectors(v)
	}
	set.InsufficientReference = set.ReferenceSize < novelty.LeastPatches
	if set.InsufficientReference && set.Reason == "" {
		set.Reason = noveltySmall
	}
	return set
}

// The sources of an expected rate of false marks.
const (
	noveltyBasisOthers = "cubes of the masks of the set, each compared with the other masks"
	noveltyBasisSame   = "cubes of the only mask of the set, each compared with the rest of it, which is more alike than another scan"
)

// falseMarks compares the set with itself, as the structure is compared with it.
func (g *noveltyGroup) falseMarks(ctx context.Context, minZ float64) (*dicomFalseMarks, error) {
	usual, err := novelty.LeaveOneOut(ctx, g.references)
	if err != nil || len(usual) == 0 {
		return nil, err
	}
	g.usual = usual
	basis, hits := noveltyBasisOthers, 0
	if len(g.references) == 1 {
		basis = noveltyBasisSame
	}
	for _, z := range usual {
		if z >= minZ {
			hits++
		}
	}
	return &dicomFalseMarks{stats.RateOf(hits, len(usual)), basis}, nil
}

// measureRegions describes the voxels of the regions, which lie in the reviewed
// mask.
func (s *Server) measureRegions(ctx context.Context, collection string, own *dicomReviewed, regions []dicomNoveltyRegion, memory *dicomMemory) error {
	if len(regions) == 0 {
		return nil
	}
	mask, err := s.loadDicomMask(ctx, collection, own.mask.Key)
	if err != nil {
		return err
	}
	memory.release()
	return s.readDicomSeries(ctx, collection, mask.SeriesKey, func(d *dicomSeries) error {
		structure, err := d.reviewStructure(ctx, own.kind, own.align, mask, memory)
		if err != nil {
			return err
		}
		for i := range regions {
			b := &regions[i].Bounds
			if m, ok := structure.MeasureBox(segment.Box{Slices: segment.Range(b.Slices), Rows: segment.Range(b.Rows), Columns: segment.Range(b.Columns)}); ok {
				regions[i].Density, regions[i].Deviation = &m.Density, &m.Deviation
			}
		}
		return nil
	})
}

func (g *noveltyGroup) score(ctx context.Context, mine *novelty.Set) (novelty.Score, error) {
	if g.name == noveltySelf {
		return novelty.Self(ctx, mine)
	}
	return novelty.Compare(ctx, mine, g.references)
}

func (n *dicomNovelty) addRegions(mine *dicomVectors, groups []*noveltyGroup, scores []novelty.Score, laid *dicomAlignment) {
	regions := novelty.Regions(mine.set, scores, n.MinZ)
	n.RegionsTotal = len(regions)
	for _, r := range regions[:min(len(regions), dicomReviewMaxListed)] {
		region := dicomNoveltyRegion{dicomPlaced: mine.placed(&r, laid), VolumeMl: roundTo(r.VolumeMl, 2), Score: roundTo(r.Score, 1), Percentiles: []dicomNoveltyPercentile{}}
		for _, at := range r.Flagged {
			g := groups[at]
			region.FlaggedBy = append(region.FlaggedBy, g.name)
			if z := scores[at].Z[r.Patch]; len(g.usual) > 0 && !math.IsNaN(z) {
				region.Percentiles = append(region.Percentiles, dicomNoveltyPercentile{g.name, stats.PercentileOf(z, g.usual), len(g.usual)})
			}
			if best := scores[at].Best[r.Patch]; !math.IsNaN(scores[at].Z[r.Patch]) {
				region.Evidence = append(region.Evidence, g.vectors[best.Reference].match(g.name, best.Patch, best.Distance))
			}
		}
		n.Regions = append(n.Regions, region)
	}
}

// addSimilar lists the places of all sets most like the cube next to a voxel.
func (n *dicomNovelty) addSimilar(mine *dicomVectors, groups []*noveltyGroup, voxel *dicomSeed) {
	if voxel == nil || len(mine.set.Patches) == 0 {
		return
	}
	place := mine.frame.Place(float64(voxel.Slice), float64(voxel.Row), float64(voxel.Column))
	cube, nearest := 0, math.Inf(1)
	for i := range mine.set.Patches {
		if mm := register.Distance(place, mine.set.Centre(i)); mm < nearest {
			cube, nearest = i, mm
		}
	}
	var references []novelty.Reference
	var names []string
	var vectors []*dicomVectors
	for _, g := range groups {
		for i, r := range g.references {
			r.ToQuery = nil // the most similar place anywhere
			references, names, vectors = append(references, r), append(names, g.name), append(vectors, g.vectors[i])
		}
	}
	for _, m := range novelty.Similar(mine.set, cube, references, dicomNoveltySimilar) {
		n.Similar = append(n.Similar, vectors[m.Reference].match(names[m.Reference], m.Patch, m.Distance))
	}
}

// noveltyGroups loads the sets that were asked for.
func (s *Server) noveltyGroups(ctx context.Context, q *dicomReviewRequest, mine *dicomVectors, dates []*dicomReviewDate, memory *dicomMemory) ([]*noveltyGroup, error) {
	var groups []*noveltyGroup
	for _, load := range []struct {
		name string
		fill func(*noveltyGroup) error
	}{
		{noveltySelf, func(g *noveltyGroup) error { g.add(mine, novelty.Reference{}); return nil }},
		{noveltyPrior, func(g *noveltyGroup) error { return s.priorVectors(ctx, q, g, mine, dates, memory) }},
		{noveltyContralateral, func(g *noveltyGroup) error { return s.contralateralVectors(ctx, q, g, mine, memory) }},
		{noveltyReference, func(g *noveltyGroup) error { return s.referenceVectors(ctx, q, g, mine, memory) }},
	} {
		if !q.Novelty.wants(load.name) {
			continue
		}
		g := &noveltyGroup{name: load.name}
		if err := load.fill(g); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, nil
}

// addMask adds the vectors of a mask to a group; one that cannot be used is
// left out.
func (s *Server) addMask(ctx context.Context, g *noveltyGroup, mine *dicomVectors, collection, key string, r novelty.Reference, memory *dicomMemory) error {
	v, err := s.structureVectors(ctx, collection, key, mine.space(), mine.hollow, memory)
	if _, refused := refusedForGood(err); refused {
		return nil
	}
	if err == nil && v.set.SameSpace(mine.set) {
		g.add(v, r)
	}
	return err
}

// priorVectors takes the latest dates before the reviewed one, laid on it.
func (s *Server) priorVectors(ctx context.Context, q *dicomReviewRequest, g *noveltyGroup, mine *dicomVectors, dates []*dicomReviewDate, memory *dicomMemory) error {
	at := slices.IndexFunc(dates, func(d *dicomReviewDate) bool { return d.current })
	g.reason = noveltyNone
	for _, date := range dates[max(0, at-dicomNoveltyMaxPriors):at] {
		memory.release() // the alignment takes its own
		align, err := s.alignStoredMask(ctx, q.Collection, date.mask.Key, mine.mask.Key)
		if _, refused := refusedForGood(err); refused || err == nil && align.report.Status == register.StatusUnreliable {
			g.reason = noveltyNotLaid
			continue
		}
		if err != nil {
			return err
		}
		if err := s.addMask(ctx, g, mine, q.Collection, date.mask.Key, novelty.Reference{ToQuery: &align.toReference}, memory); err != nil {
			return err
		}
	}
	switch {
	case len(g.vectors) > 0:
		g.reason = ""
	case g.reason == noveltyNone && at > 0:
		g.reason = noveltyNoVectors
	}
	return nil
}

// contralateralVectors takes the same organ of the other side of the series.
func (s *Server) contralateralVectors(ctx context.Context, q *dicomReviewRequest, g *noveltyGroup, mine *dicomVectors, memory *dicomMemory) error {
	other := dicomOtherSide(dicomOrganOf(q.Organ, mine.mask))
	if other == "" {
		g.reason = noveltyNoOther
		return nil
	}
	masks, err := s.dicomMasksOf(q.Collection, q.Key)
	if err != nil {
		return err
	}
	masks = mine.comparable(masks)
	for i := range masks {
		if dicomOrganOf("", &masks[i]) == other && len(g.vectors) == 0 {
			if err := s.addMask(ctx, g, mine, q.Collection, masks[i].Key, novelty.Reference{Mirrored: true}, memory); err != nil {
				return err
			}
		}
	}
	if len(g.vectors) == 0 {
		g.reason = noveltyNone
	}
	return nil
}

// referenceVectors takes the same structure of other subjects, one mask of
// each, in order of key.
func (s *Server) referenceVectors(ctx context.Context, q *dicomReviewRequest, g *noveltyGroup, mine *dicomVectors, memory *dicomMemory) error {
	docs, err := s.dicomDocsByMeta(q.Novelty.ReferenceCollection, dicomKindMask, map[string][]string{dicomMetaLabel: {mine.mask.Label}})
	if err != nil {
		return errDicomDocumentRead
	}
	wanted := s.wantedDemographics(ctx, q, g, mine)
	seen := map[string]bool{mine.mask.subject: true, "": true}
	for _, info := range mine.comparable(s.finishedMasks(q.Novelty.ReferenceCollection, docs)) {
		if seen[info.subject] || len(g.vectors) == dicomNoveltyMaxMasks {
			continue
		}
		if wanted.known() {
			switch theirs := s.demographicsOf(ctx, q.Novelty.ReferenceCollection, &info); {
			case !theirs.known():
				g.filter.Unknown++
			case !wanted.near(theirs):
				g.filter.LeftOut++
				continue
			}
		}
		seen[info.subject] = true
		if err := s.addMask(ctx, g, mine, q.Novelty.ReferenceCollection, info.Key, novelty.Reference{}, memory); err != nil {
			return err
		}
	}
	if len(g.vectors) == 0 {
		g.reason = noveltyNoSubjects
	}
	return nil
}

// wantedDemographics are the facts others must be near to, empty for no
// filter. The group is told which it is.
func (s *Server) wantedDemographics(ctx context.Context, q *dicomReviewRequest, g *noveltyGroup, mine *dicomVectors) dicomDemographics {
	g.filter = &dicomNoveltyDemographics{Filter: noveltyFilterNone, Reason: noveltyFilterOff}
	if want := q.Novelty.MatchDemographics; want != nil && !*want {
		return dicomDemographics{}
	}
	own := s.demographicsOf(ctx, q.Collection, mine.mask)
	if !own.known() {
		g.filter.Reason = noveltyFilterUnknown
		return own
	}
	g.filter.Filter, g.filter.Reason = noveltyFilterBoth, ""
	return own
}

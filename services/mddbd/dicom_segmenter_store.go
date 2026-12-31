package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"mddb/internal/locate"
	"mddb/internal/novelty"
	"mddb/internal/register"
	"mddb/internal/segment"
	"mddb/internal/segmenter"
)

// What a segmentation model returned becomes masks of the series, through the
// same steps as every other mask.

// dicomSegmented is a structure of a result with the names its mask gets.
type dicomSegmented struct {
	segmenter.Structure

	organ, label, slug string
}

// nameStructures gives the structures of a result their names. Those without a
// mask are listed with the reason.
func (c *dicomSegmenterConfig) nameStructures(result *segmenter.Result) (named []dicomSegmented, problems []dicomSegmenterProblem) {
	taken := map[string]int{}
	for _, structure := range result.Structures {
		organ, stored := c.organ(structure.Name)
		switch {
		case !stored:
			problems = append(problems, dicomSegmenterProblem{structure.Name, "leftOut", "the operator left this structure out"})
			continue
		case structure.Voxels == 0:
			problems = append(problems, dicomSegmenterProblem{structure.Name, "empty", "the model found no voxel of it"})
			continue
		}
		taken[organ]++
		named = append(named, dicomSegmented{Structure: structure, organ: organ})
	}
	start := modelSlug(result.Model)
	slugs := map[string]bool{}
	for i := range named {
		n := &named[i]
		if taken[n.organ] > 1 {
			n.organ = "" // two structures are this organ, so neither is all of it
		}
		n.label = cmp.Or(dicomOrganLabels[locate.Organ(n.organ)], dicomMaskLabel(n.Name), "Structure")
		slug := dicomMaskSlug(start + cmp.Or(n.organ, n.Name))
		if slugs[slug] || slug == dicomMaskSlug(start) {
			slug = dicomMaskSlug(fmt.Sprintf("%s label %d", start, n.Label))
		}
		n.slug, slugs[slug] = slug, true
	}
	return named, problems
}

// modelSlug starts the names of the masks of a model in one version, so that the
// next version, another model and the server keep theirs beside them.
func modelSlug(m segmenter.Model) string {
	sum := sha256.Sum256([]byte(m.ID + "\n" + m.Version))
	return "model " + hex.EncodeToString(sum[:4]) + " "
}

// structure is what the mask document calls it.
func (n *dicomSegmented) structure() string {
	return cmp.Or(n.organ, dicomModelStructure+n.Name)
}

// store makes the masks of a result, some at a time.
func (r *dicomSegmenterRun) store(ctx context.Context, i int, result *segmenter.Result, digest string) error {
	// The permission may have been taken away while the model was working.
	if err := r.s.mayStoreDicom(ctx, r.job.Collection); err != nil {
		return err
	}
	named, problems := r.s.Dicom.Segmenter.nameStructures(result)
	r.change(i, func(series *dicomSegmenterSeries) { series.NotStored = append(series.NotStored, problems...) })
	if len(named) == 0 {
		return nil
	}
	made := dicomMadeByModel{Model: result.Model, Contract: segmenter.ContractVersion, At: time.Now().UTC().Format(dicomSortableTime)}
	memory := &dicomMemory{}
	defer memory.release()
	batch := len(named)
	for start := 0; start < len(named); start += batch {
		var masks []*dicomNewMask
		err := r.s.readDicomSeries(ctx, r.job.Collection, r.job.Series[i].Key, func(d *dicomSeries) (err error) {
			if dicomSeriesDigest(d.manifest) != digest {
				return errDicomMaskStale
			}
			if batch, err = dicomMaskBatch(dicomDims(d.manifest), len(named)); err != nil {
				return err
			}
			part := named[start:min(start+batch, len(named))]
			if err := patiently(ctx, func() error { return memory.reserve(ctx, d.splitBytes(len(part)), errDicomMasksTooLarge) }); err != nil {
				return err
			}
			masks, err = d.modelMasks(ctx, result, part, made)
			return err
		})
		if err != nil {
			return err
		}
		for _, mask := range masks {
			if err := r.keep(ctx, i, mask); err != nil {
				return err
			}
		}
	}
	return nil
}

// keep stores a mask and adds it to the job.
func (r *dicomSegmenterRun) keep(ctx context.Context, i int, n *dicomNewMask) error {
	key, _, err := r.s.storeDicomMask(ctx, r.job.Collection, r.job.Series[i].Key, n)
	if errors.Is(err, errDicomMaskDecided) {
		r.change(i, func(series *dicomSegmenterSeries) {
			series.NotStored = append(series.NotStored, dicomSegmenterProblem{n.label, "decided", err.Error()})
		})
		return nil
	}
	if err != nil {
		return err
	}
	r.change(i, func(series *dicomSegmenterSeries) {
		series.Masks = append(series.Masks, dicomSegmenterMask{
			Key: key, Label: n.label, Structure: n.modelled.Structure, Organ: n.modelled.organ, VoxelCount: n.stats.Voxels, VolumeMm3: n.stats.VolumeMm3,
			Confidence: n.modelled.confidence, Incomplete: n.modelled.incomplete,
		})
	})
	return nil
}

// modelMasks splits some structures off a result and measures them.
func (d *dicomSeries) modelMasks(ctx context.Context, result *segmenter.Result, list []dicomSegmented, made dicomMadeByModel) ([]*dicomNewMask, error) {
	release := noRelease
	err := patiently(ctx, func() (err error) { release, err = takeDicomShare(ctx, dicomSegmentPlaces, 1); return err })
	if err != nil {
		return nil, err
	}
	defer release()
	frame, err := d.dicomFrame()
	if err != nil {
		return nil, err
	}
	split, err := result.Split(labelsOf(list))
	if err != nil {
		return nil, err
	}
	masks := make([]*dicomNewMask, len(list))
	for i := range list {
		n := &list[i]
		mask := split[n.Label]
		made.Structure = n.structure()
		masks[i] = &dicomNewMask{label: n.label, slug: n.slug, method: dicomMaskOfSegmenter, mask: mask, modelled: &dicomModelled{
			dicomMadeByModel: made, organ: n.organ, confidence: n.Confidence, incomplete: touchesEnd(mask),
			vectors: modelVectorsOf(result, n.Vector, mask, frame), dimension: result.Dimension,
		}}
		if err := d.measureMask(ctx, masks[i]); err != nil {
			return nil, err
		}
	}
	return masks, nil
}

// modelVectorsOf are the vectors of a structure: that of the whole, and those of
// the places whose centre lies in it. It is nil when there are none.
func modelVectorsOf(result *segmenter.Result, whole []float32, mask *segment.Mask, frame *register.Frame) *novelty.Set {
	if result.Dimension == 0 {
		return nil
	}
	// Without places the step means nothing, but a set has one.
	set := &novelty.Set{Space: &novelty.Space{Name: result.Model.Space(result.Dimension), StepMm: 1, CubeMm: 1, Whole: whole}}
	if p := result.Patches; p != nil {
		set.Origin, set.Count, set.Space.StepMm, set.Space.CubeMm = p.OriginMm, p.Dimensions, p.StepMm, p.SizeMm
		for _, patch := range p.List {
			centre := set.Origin
			for a := range centre {
				centre[a] += float64(patch.At[a]) * p.StepMm
			}
			if v, ok := frame.Nearest(centre); ok && mask.At(v.Slice, v.Row, v.Column) {
				set.Patches = append(set.Patches, novelty.Patch{At: patch.At, Vector: patch.Vector})
			}
		}
	}
	if whole == nil && len(set.Patches) == 0 {
		return nil
	}
	return set
}

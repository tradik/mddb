package main

import (
	"context"

	"mddb/internal/locate"
	"mddb/internal/spine"
)

// What the search for organs needs beside the series: the place of the sacrum,
// and what an earlier search in the same series has found.

const (
	dicomCaveatPancreas = "The outline holds the body and the tail of the pancreas. Without contrast agent its head cannot be told from the duodenum, " +
		"so it is left out, and small focal lesions cannot be seen at all. The volume is that of the outlined part."
	dicomCaveatRibs    = "The part of every rib next to the spine is left out."
	dicomCaveatLungs   = "The volume is that of the part of the lung in the scan, its vessels included."
	dicomCaveatPsoas   = "The muscle is outlined from the spine to where it joins the iliacus muscle, or as far as it can be told from its neighbours."
	dicomCaveatHead    = "The mask is the ball that fits the head of the thigh bone best, not its outline."
	dicomCaveatFilling = "The mask holds the content and the wall. Its volume changes with how full the organ is and says nothing about disease."
)

// dicomOrganCaveats say what the mask of an organ holds.
var dicomOrganCaveats = map[locate.Organ]string{
	locate.Pancreas: dicomCaveatPancreas, locate.LeftRibs: dicomCaveatRibs, locate.RightRibs: dicomCaveatRibs,
	locate.LeftLung: dicomCaveatLungs, locate.RightLung: dicomCaveatLungs, locate.LeftPsoas: dicomCaveatPsoas, locate.RightPsoas: dicomCaveatPsoas,
	locate.LeftFemoralHead: dicomCaveatHead, locate.RightFemoralHead: dicomCaveatHead,
	locate.Stomach: dicomCaveatFilling, locate.UrinaryBladder: dicomCaveatFilling,
}

// dicomOrganSearch keeps the finder of a series, so that the organs of one
// request are searched beside each other. It serves one request.
type dicomOrganSearch struct {
	finder *locate.Finder
	digest string
}

// find looks for an organ. digest names the slices the finder was made from.
func (o *dicomOrganSearch) find(ctx context.Context, series locate.Series, digest string, organ locate.Organ) (*locate.Found, error) {
	if o.finder == nil || o.digest != digest {
		finder, err := locate.NewFinder(ctx, series)
		if err != nil {
			return nil, err
		}
		o.finder, o.digest = finder, digest
	}
	o.finder.Reread(series.Reader)
	return o.finder.Find(ctx, organ)
}

// besideSpine are the organs that have to be told from the lumbar spine.
var besideSpine = map[locate.Organ]bool{locate.Sacrum: true, locate.LeftHipBone: true, locate.RightHipBone: true}

// findSacrum takes the lower end of the lumbar spine from the analysis of the
// spine, which it makes when there is none. Without one the sacrum is refused.
func (s *Server) findSacrum(ctx context.Context, req *dicomSegmentRequest) error {
	if req.sacrum != nil || !besideSpine[locate.Organ(req.Organ)] {
		return nil
	}
	if err := s.spineFirst(ctx, req.Collection, req.Key); err != nil {
		return err
	}
	d, err := s.openDicomSeries(ctx, req.Collection, req.Key)
	if err == nil {
		if seen, _ := s.latestAnalysis(req.Collection, d, dicomAnalysisSpine); seen != nil {
			req.sacrum = sacrumOf(seen.(*spine.Spine))
		}
	}
	return err
}

// sacrumOf is the lower end of the lowest lumbar vertebra, nil when the analysis
// did not see the sacrum.
func sacrumOf(s *spine.Spine) *locate.Endplate {
	switch s.LabelBasis {
	case spine.BasisSacrum, spine.BasisRibsAndSacrum, spine.BasisConflict:
	default:
		return nil
	}
	end := s.Vertebrae[len(s.Vertebrae)-1].LowerEndplate
	return &locate.Endplate{Centre: end.Centre.Voxel, Normal: end.Normal}
}

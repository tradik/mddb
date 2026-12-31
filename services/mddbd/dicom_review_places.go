package main

import (
	"context"
	"math"

	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/stats"
)

// The dense foci over the dates, and what each date shows at their places. A
// place is taken from the nearest date the focus was seen at, through the
// outlines of the organ, so that a density that was raised before there was a
// focus, or is left after one, is seen too.

const dicomClassDetected = "detected"

// dicomFocusProbe is what a scan shows at the place of a focus.
type dicomFocusProbe struct {
	// FromDate is the date the place is known from. Centre and CentreMm are in
	// the scan of this date.
	FromDate string       `json:"fromDate"`
	Centre   dicomSeed    `json:"centre"`
	CentreMm register.Vec `json:"centreMm"`
	// RadiusMm is that of the larger sphere, the error of the place included.
	RadiusMm float64            `json:"radiusMm"`
	Spheres  []dicomFocusSphere `json:"spheres"`
	// PeakHu is the highest average over about 2 mm in the larger sphere,
	// DifferenceHu how far it lies above the median of the tissue next to it.
	PeakHu       float64 `json:"peakHu"`
	DifferenceHu float64 `json:"differenceHu"`
	// Uncertainty is that of centreMm and peakHu.
	Uncertainty dicomErrors `json:"uncertainty"`
	// Tissue describes the averages over 2 mm of the organ around the sphere.
	Tissue    stats.Density   `json:"tissue"`
	FromThem  stats.Deviation `json:"deviationFromTissue"`
	FromOrgan stats.Deviation `json:"deviationFromOrgan"`
	// Brightest is absent when nothing is denser than the tissue.
	Brightest *dicomFocusGroup `json:"brightest,omitempty"`
	// ExpectedFalseMarkRate is the part of other places of the organ that are at
	// least as dense when searched in the same way.
	ExpectedFalseMarkRate *dicomFalseMarks `json:"expectedFalseMarkRate,omitempty"`
}

type dicomFocusSphere struct {
	RadiusMm float64 `json:"radiusMm"`
	Voxels   int     `json:"voxels"`
	MaxHu    float64 `json:"maxHu"`
	MeanHu   float64 `json:"meanHu"`
	// Uncertainty is that of meanHu.
	Uncertainty dicomErrors `json:"uncertainty"`
}

type dicomFocusGroup struct {
	Centre        dicomSeed    `json:"centre"`
	CentreMm      register.Vec `json:"centreMm"`
	Voxels        int          `json:"voxels"`
	VolumeMm3     float64      `json:"volumeMm3"`
	MaxDiameterMm float64      `json:"maxDiameterMm"`
	OffsetMm      float64      `json:"offsetMm"`
	// Uncertainty is that of maxDiameterMm and offsetMm.
	Uncertainty dicomErrors `json:"uncertainty"`
}

// dicomFalseMarks is how often a mark is expected where there is nothing.
type dicomFalseMarks struct {
	stats.Frequency

	Basis string `json:"basis"`
}

const dicomPlacesBasis = "other places of the same organ in the same scan, searched in the same way"

// dicomKnownPlace is where a focus was seen, in the frame the dates share.
type dicomKnownPlace struct {
	date  int
	focus *review.DenseFocus
	at    register.Vec
}

// focusHistories follows the foci over the dates and measures at their places.
func (s *Server) focusHistories(ctx context.Context, q *dicomReviewRequest, dates []*dicomReviewDate, memory *dicomMemory) ([]dicomFocusHistory, error) {
	seen := make([]review.Seen, len(dates))
	for i, date := range dates {
		seen[i] = date.sightings()
	}
	tracked := review.Track(seen)
	out := make([]dicomFocusHistory, len(tracked))
	places := make([][]dicomKnownPlace, len(tracked)) // where each was seen
	for n, h := range tracked {
		out[n] = dicomFocusHistory{CentreMm: dicomPoint(h.Place), Dates: make([]dicomFocusAtDate, len(dates))}
		for i, sighting := range h.Dates {
			at := &out[n].Dates[i]
			*at = dicomFocusAtDate{
				StudyDate: dates[i].mask.StudyDate, SeriesKey: dates[i].mask.SeriesKey, MaskKey: dates[i].mask.Key, State: sighting.State, assessed: seen[i].Assessed,
			}
			if sighting.Focus < 0 {
				continue
			}
			focus := &seen[i].Foci[sighting.Focus]
			at.Focus, at.Classification = new(newDicomDenseFocus(focus, nil)), dicomClassDetected
			if before := places[n]; len(before) > 0 {
				at.since(&before[len(before)-1], dates, i, focus, sighting.DisplacementMm)
			}
			places[n] = append(places[n], dicomKnownPlace{i, focus, seen[i].Places[sighting.Focus]})
			at.shared = newDicomSharedPlace(dates[i], seen[i].Places[sighting.Focus])
			at.stone = dates[i].seen.stone(sighting.Focus).facts
		}
		out[n].History = stoneHistory(out[n].Dates, "")
	}
	if len(out) == 0 {
		return out, nil
	}
	for i := range dates {
		if err := s.probeDate(ctx, q, dates, i, places, out, memory); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// sightings are the foci of a date with their places in the frame of the
// reviewed mask.
func (d *dicomReviewDate) sightings() review.Seen {
	if d.seen == nil {
		return review.Seen{}
	}
	out := review.Seen{Foci: d.seen.foci.List, Assessed: d.notAssessed() == ""}
	toFrame := d.toFrame()
	for i := range out.Foci {
		out.Places = append(out.Places, toFrame.Apply(out.Foci[i].CentreMm))
	}
	return out
}

// toFrame takes a place of the scan to the frame the dates share. The reviewed
// date may be laid on a reference of its own; here its places are those of its
// own frame.
func (d *dicomReviewDate) toFrame() register.Rigid {
	if d.current {
		return register.Identity()
	}
	return d.seen.align.toReference
}

// residual is what is left between the outline and that of the reviewed date.
func (d *dicomReviewDate) residual() float64 {
	if d.current {
		return 0
	}
	return d.seen.align.report.P95Mm
}

// notAssessed says why nothing can be told about the foci of a date; empty when
// something can.
func (d *dicomReviewDate) notAssessed() string {
	switch {
	case d.seen == nil:
		return d.limit
	case d.seen.foci.Contrast != "":
		return d.seen.foci.Contrast
	case !d.current && d.seen.align.report.Status == register.StatusUnreliable:
		return review.ReasonResidual
	}
	return ""
}

// since adds what changed since the focus was last seen.
func (at *dicomFocusAtDate) since(last *dicomKnownPlace, dates []*dicomReviewDate, i int, focus *review.DenseFocus, moved *float64) {
	before := dates[last.date]
	at.DisplacementMm = moved
	at.Uncertainty = dicomErrors{"displacementMm": displacementError(before.seen.align.own, dates[i].seen.align.own, math.Hypot(before.residual(), dates[i].residual()))}
	at.Beyond = at.Uncertainty.beyond(map[string]float64{"displacementMm": *moved})
	at.Change = newDicomFocusChange(before.mask.StudyDate, last.focus, focus)
}

// nearestPlace is the sighting closest in time to a date.
func nearestPlace(known []dicomKnownPlace, date int) *dicomKnownPlace {
	best := &known[0]
	for i := range known {
		if abs(known[i].date-date) < abs(best.date-date) {
			best = &known[i]
		}
	}
	return best
}

func abs(i int) int { return max(i, -i) }

// probeDate measures one date at the places of all foci.
func (s *Server) probeDate(ctx context.Context, q *dicomReviewRequest, dates []*dicomReviewDate, i int, places [][]dicomKnownPlace, out []dicomFocusHistory, memory *dicomMemory) error {
	date := dates[i]
	if reason := date.notAssessed(); reason != "" {
		for n := range out {
			out[n].Dates[i].Classification, out[n].Dates[i].Reason = review.StateNotAssessable, reason
		}
		return nil
	}
	mask, err := s.loadDicomMask(ctx, q.Collection, date.mask.Key)
	if err != nil {
		return err
	}
	memory.release()
	defer memory.release()
	return s.readDicomSeries(ctx, q.Collection, date.mask.SeriesKey, func(d *dicomSeries) error {
		structure, err := d.reviewStructure(ctx, date.seen.kind, date.seen.align, mask, memory)
		if err != nil {
			return err
		}
		slice, _, _ := date.seen.align.own.Spacing()
		for n := range out {
			from := nearestPlace(places[n], i)
			place := date.toFrame().Inverse().Apply(from.at)
			residual := math.Hypot(date.residual(), dates[from.date].residual())
			if from.date == i {
				residual = 0
			}
			probe, err := structure.Probe(ctx, place, review.ProbeRules{
				MinZ: *q.RaisedMinZ, MinDifferenceHU: *q.RaisedMinDifferenceHu, DenseHU: date.seen.foci.ThresholdHU,
				ResidualMm: residual, SizeMm: from.focus.MaxDiameterMm, SliceMm: max(slice, date.series.SliceThickness),
			})
			if err != nil {
				return err
			}
			out[n].Dates[i].probed(&probe, dates[from.date].mask.StudyDate, place, residual)
		}
		return nil
	})
}

// probed fills in what was measured at the place.
func (at *dicomFocusAtDate) probed(p *review.Probe, from string, place register.Vec, residual float64) {
	if at.Classification == "" {
		at.Classification, at.Reason = p.State, p.Reason
	}
	if len(p.Spheres) == 0 {
		return // nothing could be measured
	}
	centre := p.Centre()
	out := &dicomFocusProbe{
		FromDate: from, Centre: dicomSeed(centre), CentreMm: dicomPoint(place), RadiusMm: p.RadiusMm,
		PeakHu: p.PeakHU, DifferenceHu: p.DifferenceHU, Tissue: p.Tissue, FromThem: p.OverTissue, FromOrgan: p.Over,
		Uncertainty: dicomErrors{"peakHu": p.PeakError, "centreMm": stats.Combine(1, stats.Term{Source: stats.SourceRegistration, PlusMinus: residual})},
	}
	for _, s := range p.Spheres {
		out.Spheres = append(out.Spheres, dicomFocusSphere{s.RadiusMm, s.Voxels, s.MaxHU, s.MeanHU, dicomErrors{"meanHu": s.Errors}})
	}
	if g := p.Brightest; g != nil {
		out.Brightest = &dicomFocusGroup{
			dicomSeed(g.Centre), dicomPoint(g.CentreMm), g.Voxels, g.VolumeMm3, g.MaxDiameterMm, g.OffsetMm,
			dicomErrors{"maxDiameterMm": g.DiameterError, "offsetMm": g.OffsetError},
		}
	}
	if p.FalseMarks != nil {
		out.ExpectedFalseMarkRate = &dicomFalseMarks{*p.FalseMarks, dicomPlacesBasis}
	}
	at.Place = out
}

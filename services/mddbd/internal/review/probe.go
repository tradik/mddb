package review

import (
	"context"
	"fmt"
	"math"
	"slices"

	"mddb/internal/register"
	"mddb/internal/segment"
	"mddb/internal/stats"
)

// ProbeRules say when the density at a place counts as raised, and what is
// known of the place.
type ProbeRules struct {
	// MinZ and MinDifferenceHU are how far the place must lie above the tissue,
	// both of them; DenseHU is from when on a voxel belongs to a focus.
	MinZ, MinDifferenceHU, DenseHU float64
	// ResidualMm is how far off the place may be, for it comes from another
	// scan.
	ResidualMm float64
	// SizeMm is the diameter of the focus at the date it was seen, SliceMm the
	// thickness of a slice of this scan.
	SizeMm, SliceMm float64
}

// Probe is what a scan shows at a place where another one shows a focus.
type Probe struct {
	// State is StateRaised, StateNotRaised or StateNotAssessable, for Reason.
	State, Reason string
	RadiusMm      float64
	// Spheres are the values around the place, the smaller sphere first.
	Spheres []Sphere
	// PeakHU is the highest average of a cell of about 2 mm in the larger one.
	PeakHU, DifferenceHU float64
	PeakError            *stats.Uncertainty
	// Tissue is that of the organ next to the sphere; the deviations are those of
	// PeakHU, OverTissue from it and Over from the cells of the whole organ.
	Tissue            stats.Density
	OverTissue, Over  stats.Deviation
	Brightest         *Group
	FalseMarks        *stats.Frequency
	centre, peakVoxel segment.Voxel
}

// Sphere describes the voxels around a place.
type Sphere struct {
	RadiusMm float64
	Voxels   int
	MaxHU    float64
	MeanHU   float64
	Errors   *stats.Uncertainty
}

// Group is the connected set of the brightest voxels.
type Group struct {
	Focus

	Voxels        int
	VolumeMm3     float64
	MaxDiameterMm float64
	DiameterError *stats.Uncertainty
	// OffsetMm is how far its centre lies from the place.
	OffsetMm    float64
	OffsetError *stats.Uncertainty
}

// The states of a place.
const (
	StateRaised        = "raisedDensity"
	StateNotRaised     = "notRaised"
	StateNotAssessable = "notAssessable"
)

const (
	// probeSmallMm and probeMm are the radii of the spheres, before the residual
	// is added.
	probeSmallMm = 3
	probeMm      = 5
	// MaxResidualMm is the residual from which on the sphere is too large to say
	// anything about one place.
	MaxResidualMm = 6
	// tooThick is how many times the size of the focus a slice may measure.
	tooThick = 3
	// controlEveryMm is the distance between the places of the organ that are
	// searched in the same way, maxFalseMarks the part of them that may be as
	// dense as a raised one.
	controlEveryMm = 6
	maxFalseMarks  = 0.05
)

// The reasons of StateNotAssessable, besides Foci.Contrast.
const (
	ReasonOutside  = "the place lies outside the scan"
	ReasonResidual = "the outlines of the two dates leave too much between them to find the place again"
)

// Probe measures at a place in the axes of this scan, whether or not a focus was
// found there.
func (s *Structure) Probe(ctx context.Context, place register.Vec, rules ProbeRules) (Probe, error) {
	p := Probe{State: StateNotAssessable, RadiusMm: stats.Rounded(probeMm+rules.ResidualMm, 1)}
	if rules.ResidualMm > MaxResidualMm {
		p.Reason = ReasonResidual
		return p, ctx.Err()
	}
	centre, inScan := s.frame.Nearest(place)
	if !inScan || !s.loaded(centre) {
		p.Reason = ReasonOutside
		return p, ctx.Err()
	}
	p.centre = centre
	means, err := s.cellMeans(ctx)
	if err != nil {
		return p, err
	}
	var around []int32
	for _, radius := range []float64{probeSmallMm + rules.ResidualMm, probeMm + rules.ResidualMm} {
		around = s.sphere(place, radius)
		p.Spheres = append(p.Spheres, s.newSphere(around, radius))
	}
	search := s.search(place, probeMm+rules.ResidualMm, means)
	p.compare(s, place, means, search, rules)
	p.Brightest = s.brightest(&p, around, place, rules.ResidualMm)
	return p, ctx.Err()
}

func (s *Structure) newSphere(voxels []int32, radius float64) Sphere {
	out := Sphere{RadiusMm: stats.Rounded(radius, 1), Voxels: len(voxels), MaxHU: math.Inf(-1)}
	var h stats.Histogram
	for _, i := range voxels {
		h.Add(s.part.Values[i])
	}
	d := h.Density()
	out.MaxHU, out.MeanHU = d.Max, d.Mean
	out.Errors = stats.Combine(1, stats.Term{Source: stats.SourceNoise, PlusMinus: segment.SmallMeanError(d.SD, s.independent(len(voxels)))})
	return out
}

// sphere lists the voxels around a place, at least the nearest one.
func (s *Structure) sphere(place register.Vec, radius float64) []int32 {
	centre, _ := s.frame.Nearest(place)
	box := s.frame.Around(segment.Box{Slices: one(centre.Slice), Rows: one(centre.Row), Columns: one(centre.Column)}, radius)
	out := []int32{int32(s.part.Index(centre.Slice, centre.Row, centre.Column))} // #nosec G115 -- as in voxels
	for z := box.Slices.Start; z < box.Slices.End; z++ {
		for y := box.Rows.Start; y < box.Rows.End; y++ {
			for x := box.Columns.Start; x < box.Columns.End; x++ {
				v := segment.Voxel{Slice: z, Row: y, Column: x}
				if v != centre && s.loaded(v) && register.Distance(place, s.frame.Place(float64(z), float64(y), float64(x))) <= radius {
					out = append(out, int32(s.part.Index(z, y, x))) // #nosec G115 -- as in voxels
				}
			}
		}
	}
	return out
}

func one(i int) segment.Range { return segment.Range{Start: i, End: i + 1} }

// cellPlace is the middle of a cell in the axes of the patient.
func (s *Structure) cellPlace(cell int) register.Vec {
	x, y, z := s.grid.Place(cell)
	middle := func(start, at, factor int) float64 { return float64(start+at*factor) + float64(factor-1)/2 }
	b := s.part.Box
	return s.frame.Place(middle(b.Slices.Start, z, s.factor[2]), middle(b.Rows.Start, y, s.factor[1]), middle(b.Columns.Start, x, s.factor[0]))
}

// found is the densest cell of a sphere, -1 for none.
type found struct {
	cell int
	hu   float64
}

// search finds the densest cell around a place, in the organ with its hollow or
// next to the place.
func (s *Structure) search(place register.Vec, radius float64, means []float64) found {
	best := found{cell: -1, hu: math.Inf(-1)}
	centre, _ := s.frame.Nearest(place)
	cx, cy, cz := s.grid.Place(s.cell(s.part.Index(centre.Slice, centre.Row, centre.Column)))
	reach := func(a int) int { return int(radius/s.grid.Size[a]) + 1 }
	for z := max(0, cz-reach(2)); z <= min(s.grid.NZ-1, cz+reach(2)); z++ {
		for y := max(0, cy-reach(1)); y <= min(s.grid.NY-1, cy+reach(1)); y++ {
			for x := max(0, cx-reach(0)); x <= min(s.grid.NX-1, cx+reach(0)); x++ {
				cell := s.grid.Index(x, y, z)
				mm := register.Distance(place, s.cellPlace(cell))
				if mm <= radius && (s.solid[cell] || mm <= probeSmallMm || x == cx && y == cy && z == cz) && means[cell] > best.hu {
					best = found{cell, means[cell]}
				}
			}
		}
	}
	return best
}

// nearDense marks the cells in and around the dense foci of the whole part.
func (s *Structure) nearDense(denseHU float64) []bool {
	dense := make([]bool, s.grid.Count())
	for i, v := range s.part.Values {
		if float64(v) >= denseHU {
			dense[s.cell(i)] = true
		}
	}
	return s.grid.Near(dense, controlEveryMm)
}

// control is what a sphere is compared with.
type control struct {
	// whole is the organ outside the sphere, ring the part of it next to the sphere.
	whole, ring stats.Histogram
	// others are the densest cells of spheres at other places of the organ.
	others []float64
}

// control gathers the cells of the organ outside a sphere, but for those to leave out.
func (s *Structure) control(place register.Vec, radius float64, means []float64, leaveOut []bool) (c control) {
	every := [3]int{}
	for a := range every {
		every[a] = max(1, int(controlEveryMm/s.grid.Size[a]))
	}
	for cell, in := range s.inside {
		if !in || leaveOut[cell] {
			continue
		}
		at := s.cellPlace(cell)
		mm := register.Distance(place, at)
		hu := int16(math.Round(means[cell])) // #nosec G115 -- a mean of int16 values
		if mm > radius {
			c.whole.Add(hu)
			if mm <= radius+ringToMm {
				c.ring.Add(hu)
			}
		}
		if x, y, z := s.grid.Place(cell); mm > 2*radius && x%every[0] == 0 && y%every[1] == 0 && z%every[2] == 0 {
			c.others = append(c.others, s.search(at, radius, means).hu)
		}
	}
	return c
}

// compare sets the densest cell against the tissue next to the sphere, against
// the whole organ, and against the densest cells of other places of the organ,
// for the densest of many is always somewhat dense.
func (p *Probe) compare(s *Structure, place register.Vec, means []float64, best found, rules ProbeRules) {
	p.PeakHU = stats.Rounded(best.hu, 1)
	first := s.voxels([]int32{int32(best.cell)})[0] // #nosec G115 -- a cell of the part
	p.peakVoxel = s.part.Voxel(int(first))
	c := s.control(place, p.RadiusMm, means, s.nearDense(rules.DenseHU))
	if c.ring.Count() == 0 {
		c.ring = c.whole
	}
	usual := c.whole.Density()
	p.Tissue = c.ring.Density()
	floor := func(d stats.Density) *stats.Density {
		d.RobustSD, d.SD = max(leastSD, d.RobustSD), max(leastSD, d.SD)
		return &d
	}
	p.OverTissue = stats.Deviate(best.hu, floor(p.Tissue), &p.Tissue.Mean, s.noise())
	p.Over = stats.Deviate(best.hu, floor(usual), nil, nil)
	p.DifferenceHU = stats.Rounded(best.hu-p.Tissue.Median, 1)
	noise := usual.RobustSD
	p.PeakError = stats.Combine(1, stats.Term{Source: stats.SourceNoise, PlusMinus: 2 * noise})
	p.PeakError.Interval = &stats.Interval{Low: stats.Rounded(best.hu-p.PeakError.PlusMinus, 1), High: stats.Rounded(best.hu+p.PeakError.PlusMinus, 1)}
	if thin := rules.SizeMm / max(cellMm, rules.SliceMm); thin > 0 && thin < 1 && p.DifferenceHU > 0 {
		// A focus thinner than what is averaged shows only that part of its density.
		p.PeakError.Interval.High = stats.Rounded(p.Tissue.Median+(p.DifferenceHU+p.PeakError.PlusMinus)/thin, 1)
		p.PeakError.Bias = stats.BiasLow
	}
	if len(c.others) > 0 {
		p.FalseMarks = new(stats.RateOf(len(slices.DeleteFunc(c.others, func(hu float64) bool { return hu < best.hu })), len(c.others)))
	}
	p.judge(rules)
}

func (p *Probe) judge(rules ProbeRules) {
	switch {
	case p.Tissue.Voxels == 0:
		p.Reason = "no tissue of the organ is left to compare the place with"
	case p.DifferenceHU >= rules.MinDifferenceHU && *p.OverTissue.ZRobust >= rules.MinZ && *p.Over.ZRobust >= rules.MinZ &&
		(p.FalseMarks == nil || p.FalseMarks.Rate <= maxFalseMarks):
		p.State = StateRaised
	case rules.SizeMm > 0 && rules.SliceMm > tooThick*rules.SizeMm:
		p.Reason = fmt.Sprintf("slices of %.3g mm are too thick to show a focus of %.3g mm", rules.SliceMm, rules.SizeMm)
	default:
		p.State = StateNotRaised
	}
}

// brightest is the connected group around the brightest voxel of the densest
// cell, down to the middle between it and the tissue.
func (s *Structure) brightest(p *Probe, around []int32, place register.Vec, residual float64) *Group {
	top, at := math.Inf(-1), -1
	for _, i := range s.voxels([]int32{int32(s.cell(s.part.Index(p.peakVoxel.Slice, p.peakVoxel.Row, p.peakVoxel.Column)))}) { // #nosec G115 -- a cell of the part
		if v := float64(s.part.Values[i]); v > top {
			top, at = v, int(i)
		}
	}
	if top <= p.Tissue.Median {
		return nil
	}
	set := make([]bool, len(s.part.Values))
	for _, i := range around {
		set[i] = float64(s.part.Values[i]) >= (top+p.Tissue.Median)/2
	}
	set[at] = true // the cell can reach beyond the sphere
	grid := s.voxelGrid()
	group := grid.Component(set, at)
	diameter, along := s.longest(group)
	g := &Group{
		Focus: s.focus(group), Voxels: len(group), VolumeMm3: stats.Rounded(float64(len(group))*grid.CellVolume(), 1),
		MaxDiameterMm: stats.Rounded(diameter, 1), DiameterError: stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: along}),
	}
	g.OffsetMm = stats.Rounded(register.Distance(place, g.CentreMm), 1)
	g.OffsetError = stats.Combine(1, stats.Term{Source: stats.SourceVoxel, PlusMinus: along / 2}, stats.Term{Source: stats.SourceRegistration, PlusMinus: residual})
	return g
}

// Centre is the voxel of the place.
func (p *Probe) Centre() segment.Voxel { return p.centre }

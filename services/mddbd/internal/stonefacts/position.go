package stonefacts

import (
	"context"
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/register"
	"mddb/internal/review"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

const (
	// kidneyEndMm is how well the outline of a kidney shows its ends.
	kidneyEndMm = 3
	// roundKidney is the ratio of the first two diameters below which the longest
	// one says little about the axis.
	roundKidney = 1.2
	// focusHu and focusVoxels are the rules package review finds foci by.
	focusHu, focusVoxels = 130, 2
	// sameFocusMm is how far its centre may lie from that of the mask.
	sameFocusMm = 4
)

// Reasons for a missing position.
const (
	ReasonNoKidney      = "the kidney is not marked"
	ReasonKidneyCut     = "the scan ends inside the kidney, so its length is not known"
	reasonRightAngles   = "the slices lie at an angle to their stack"
	reasonNoSuchFocus   = "the search for dense foci in the kidney does not find this one"
	reasonContrastAgent = "the series was made with contrast agent"
)

// position tells where in the kidney the focus lies.
func position(g *trunk.Geometry, centre Vec, kidney *segment.Mask) Position {
	if kidney == nil || kidney.Count() == 0 {
		return Position{Reason: ReasonNoKidney}
	}
	if b, _ := kidney.Bounds(); b.Slices.Start == 0 || b.Slices.End == g.Dims.Slices {
		return Position{Reason: ReasonKidneyCut}
	}
	r := newRegion(g, voxelsOf(kidney))
	axes := r.axes()
	long := axes[0]
	const upright = 0.5 // of its length towards the head
	if r.extent(long) < roundKidney*r.extent(axes[1]) || math.Abs(long[2]) < upright {
		long = Vec{0, 0, 1}
	}
	long = trunk.Along(Vec{}, long, math.Copysign(1, long[2])) // towards the head
	length := r.extent(long)
	low := math.Inf(1)
	for _, v := range r.voxels {
		low = min(low, trunk.Dot(r.place(v), long))
	}
	low -= g.Extent(long) / 2
	at := (trunk.Dot(centre, long) - low) / length
	along := measured.New(at, 2, measured.Even(basisKidney, kidneyEndMm/length))
	size := measured.New(length, 0, measured.Even(basisKidney, kidneyEndMm*math.Sqrt2), measured.Even(basisVoxel, g.Extent(long)))
	p := Position{Third: thirdOf(at), Along: &along, KidneyLengthMm: &size, LongAxis: &long}
	for _, place := range [3]float64{along.Uncertainty.Low, at, along.Uncertainty.High} {
		if t := thirdOf(place); !slices.Contains(p.ThirdsPossible, t) {
			p.ThirdsPossible = append(p.ThirdsPossible, t)
		}
	}
	p.FromKidneyCentreMm = pointer(fromCentre(trunk.Minus(centre, r.centre), long))
	return p
}

func pointer(v Vec) *Vec {
	for i := range v {
		v[i] = measured.Rounded(v[i], 1)
	}
	return &v
}

// fromCentre turns a way into parts along the kidney, to the left and to the
// back, so that a kidney that leans more at another date changes little.
func fromCentre(d, long Vec) Vec {
	left := trunk.Along(Vec{1, 0, 0}, long, -long[0])
	left = trunk.Along(Vec{}, left, 1/trunk.Length(left))
	back := Vec{long[1]*left[2] - long[2]*left[1], long[2]*left[0] - long[0]*left[2], long[0]*left[1] - long[1]*left[0]}
	return Vec{trunk.Dot(d, long), trunk.Dot(d, left), trunk.Dot(d, back)}
}

func thirdOf(at float64) string {
	switch {
	case at < 1.0/3:
		return ThirdLower
	case at < 2.0/3:
		return ThirdMiddle
	}
	return ThirdUpper
}

// kidneyBox is what package review reads around a kidney. ok is false when the
// slices do not allow it.
func kidneyBox(g *trunk.Geometry, kidney *segment.Mask) (*register.Frame, segment.Box, bool) {
	f := &register.Frame{Dims: g.Dims, Origin: g.Origin, Steps: [3]register.Vec{g.Steps[2], g.Steps[1], g.Steps[0]}}
	const straight = 0.02
	for i := range 3 {
		a, b := g.Steps[i], g.Steps[(i+1)%3]
		if math.Abs(trunk.Dot(a, b)) > straight*trunk.Length(a)*trunk.Length(b) {
			return nil, segment.Box{}, false
		}
	}
	bounds, _ := kidney.Bounds()
	return f, f.Around(bounds, review.MarginMm), true
}

// region asks package review whether the focus lies in the collecting system, and
// whether contrast agent is in the way.
func (p *Position) region(ctx context.Context, s spine.Series, g *trunk.Geometry, kidney *segment.Mask, centre Vec) (contrast string, err error) {
	frame, box, ok := kidneyBox(g, kidney)
	if !ok {
		p.RegionReason = reasonRightAngles
		return "", nil
	}
	part, err := register.LoadPart(ctx, s.Reader, s.Dims, box)
	if err != nil {
		return "", err
	}
	structure, err := review.New(ctx, review.Kidney, frame, kidney, part)
	if err != nil {
		return "", err
	}
	foci, err := structure.DenseFoci(ctx, focusHu, focusVoxels)
	if err != nil {
		return "", err
	}
	nearest := math.Inf(1)
	for i := range foci.List {
		if d := register.Distance(foci.List[i].CentreMm, centre); d < nearest && d <= sameFocusMm {
			nearest, p.Region = d, foci.List[i].Position.Region
		}
	}
	if p.Region == "" {
		p.RegionReason = reasonNoSuchFocus
		if foci.Contrast != "" {
			p.RegionReason = foci.Contrast
		}
	}
	return foci.Contrast, nil
}

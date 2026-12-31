package vessels

import (
	"context"
	"errors"
	"fmt"
	"math"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
)

// work is what the parts of Analyse share.
type work struct {
	in       Input
	opts     Options
	geometry *trunk.Geometry
	field    *trunk.Field
	lattice  *lattice
	aorta    *aorta.Aorta
	// descent is the centreline of the aorta below the arch, downwards.
	descent []Vec
	// soft is the density of soft tissue, noise that of the voxels of the blood.
	soft, noise float64
	// smallest is the smallest diameter the scan supports.
	smallest float64
	// trunkSet are the cells of the aorta and of its wall.
	trunkSet                               []bool
	leftKidney, rightKidney, liver, spleen []bool
	cava                                   *cavaTrack
}

const (
	// cells hold a value and marks, distances and numbers while they are searched.
	latticeBytes = 26
	workBytes    = 96 << 20 // package aorta counts its own; lists, sections and masks

	// The part that is looked at, in mm from the aorta: to each side, to the front
	// and to the back, and above and below the place where it divides.
	sideMm, frontMm, backMm = 135, 130, 75
	aboveMm, belowMm        = 320, 330
)

// Bytes is about the memory Analyse needs at most for a series, without the
// voxels Reader holds itself and without a second reading by package aorta, which
// is over before the largest part here begins.
func Bytes(series Series) int64 {
	dims, spacing := series.Dims, series.Spacing
	voxels := float64(dims.Slices) * float64(dims.Rows) * float64(dims.Columns)
	mm3 := voxels * spacing.Slice * spacing.Row * spacing.Column
	mm3 = min(mm3, 2*sideMm*(frontMm+backMm)*(aboveMm+belowMm))
	voxels = min(voxels, 1.1*mm3/(spacing.Slice*spacing.Row*spacing.Column))
	side := max(cellMm, min(spacing.Slice, spacing.Row, spacing.Column))
	return max(aorta.Bytes(series), int64(mm3/(side*side*side)*latticeBytes+2.5*voxels)+workBytes)
}

// Analyse follows the vessels from the aorta of a CT series and measures them. The
// error is a *Refusal when the series does not allow reliable measurements, wraps
// ErrOptions for options out of range and masks of another series, and is that of
// ctx after a cancellation.
func Analyse(ctx context.Context, in Input, opts Options) (*Vessels, error) {
	opts, err := opts.resolve()
	if err != nil {
		return nil, err
	}
	for _, m := range []*segment.Mask{in.Organs.LeftKidney, in.Organs.RightKidney, in.Organs.Liver, in.Organs.Spleen} {
		if m != nil && m.Dims() != in.Series.Dims {
			return nil, fmt.Errorf("%w: the mask of an organ belongs to another series", ErrOptions)
		}
	}
	w := &work{in: in, opts: opts}
	if err := w.start(ctx); err != nil {
		return nil, err
	}
	if w.cava, err = w.findCava(ctx); err != nil {
		return nil, err
	}
	return w.result(ctx)
}

// start measures the aorta when that was not done, and reads the part of the
// series around it.
func (w *work) start(ctx context.Context) error {
	s := w.in.Series
	var err error
	if w.geometry, err = trunk.NewGeometry(s); err != nil {
		return refused(err)
	}
	if w.aorta = w.in.Aorta; w.aorta == nil {
		if w.aorta, err = aorta.Analyse(ctx, s, aorta.Options{Spine: w.in.Spine, MaxBytes: w.opts.MaxBytes}); err != nil {
			var r *aorta.Refusal
			if errors.As(err, &r) {
				if r.Reason == ReasonTooLarge { // what follows needs more
					r.NeedBytes = max(r.NeedBytes, Bytes(s))
				}
				return err
			}
			return fmt.Errorf("vessels: %w", err)
		}
	}
	if w.aorta.Mask == nil || w.aorta.Mask.Dims() != s.Dims || len(w.aorta.Stations) == 0 {
		return fmt.Errorf("%w: the aorta belongs to another series or has no mask", ErrOptions)
	}
	w.soft, w.noise = w.aorta.SoftTissueHu, max(1, w.aorta.NoiseHu)
	w.smallest = 3 * max(w.geometry.Largest(), s.SliceThicknessMm)
	w.descent = descentOf(w.aorta)
	low, high := w.region()
	w.lattice = latticeOf(w.geometry, low, high)
	box := w.geometry.Box(low, high)
	bytes := trunk.FieldBytes(w.geometry, box) + latticeBytes*int64(w.lattice.Count()) + workBytes
	if bytes > w.opts.MaxBytes {
		return refused(trunk.RefuseSize(bytes, w.opts.MaxBytes))
	}
	if w.field, err = trunk.NewField(ctx, s, w.geometry, box); err != nil {
		return fmt.Errorf("vessels: %w", err)
	}
	if err := w.lattice.fill(ctx, w.field); err != nil {
		return err
	}
	l, g, o := w.lattice, w.geometry, w.in.Organs
	w.trunkSet = l.Near(l.setOf(g, w.aorta.Mask), 1.05*l.Size[0])
	w.leftKidney, w.rightKidney, w.liver, w.spleen = l.setOf(g, o.LeftKidney), l.setOf(g, o.RightKidney), l.setOf(g, o.Liver), l.setOf(g, o.Spleen)
	return nil
}

// descentOf is the centreline from the arch down.
func descentOf(a *aorta.Aorta) []Vec {
	n := len(a.Stations)
	from := n - 1
	for from > 0 && a.Stations[from-1].Centre.Mm[2] > a.Stations[from].Centre.Mm[2] {
		from--
	}
	var out []Vec
	for i := from; i < n; i++ {
		out = append(out, a.Stations[i].Centre.Mm)
	}
	return out
}

// aortaAt is the middle of the aorta at a height, or its nearest end.
func (w *work) aortaAt(z float64) Vec {
	d := w.descent
	if z >= d[0][2] {
		return d[0]
	}
	for i := 1; i < len(d); i++ {
		if z >= d[i][2] {
			return between(d[i], d[i-1], (z-d[i][2])/(d[i-1][2]-d[i][2]))
		}
	}
	return d[len(d)-1]
}

// region are the corners of the part that is looked at.
func (w *work) region() (low, high Vec) {
	inf := math.Inf(1)
	low, high = Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	for _, p := range w.descent {
		for axis := range p {
			low[axis], high[axis] = min(low[axis], p[axis]), max(high[axis], p[axis])
		}
	}
	divides := low[2]
	low[0], high[0], low[1], high[1] = low[0]-sideMm, high[0]+sideMm, low[1]-frontMm, high[1]+backMm
	return Vec{low[0], low[1], divides - belowMm}, Vec{high[0], high[1], min(high[2], divides+aboveMm)}
}

type organSet struct {
	name string
	set  []bool
}

// organSets are the organs the caller gave a mask of.
func (w *work) organSets() []organSet {
	var out []organSet
	for _, o := range []organSet{{"left kidney", w.leftKidney}, {"right kidney", w.rightKidney}, {"liver", w.liver}, {"spleen", w.spleen}} {
		if o.set != nil {
			out = append(out, o)
		}
	}
	return out
}

// calciumFrom is from which density on something in the wall is calcium, beside
// blood of a density.
func (w *work) calciumFrom(blood float64) float64 {
	if blood < w.soft+enhancedHu {
		return max(130, blood+4*w.noise)
	}
	return blood + max(100, 5*w.noise)
}

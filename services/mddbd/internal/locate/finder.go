package locate

import (
	"context"
	"errors"
	"slices"

	"mddb/internal/segment"
)

// Finder looks for the organs of one series. It reads the series once and keeps
// what it found, because organs are searched beside each other.
type Finder struct {
	series Series
	// grid has the values smoothed, raw the same without that.
	grid, raw *grid
	marks     *landmarks
	// hips are nil when the scan does not show both; soughtHips says that they
	// were looked for.
	hips       *hips
	soughtHips bool
	parts      map[Organ]*part
	regions    map[Organ]*region
}

// region is what a search gave: a candidate in its window, or an error.
type region struct {
	window    *window
	candidate *candidate
	err       error
}

// NewFinder reads a series and finds its landmarks. The error is a *Refusal when
// no organ can be searched in it.
func NewFinder(ctx context.Context, s Series) (*Finder, error) {
	g, err := newGrid(ctx, s)
	if err != nil {
		return nil, err
	}
	marks, err := g.findLandmarks()
	if err != nil {
		return nil, err
	}
	raw := *g
	if err := g.smooth(ctx, marks.body); err != nil {
		return nil, err
	}
	return &Finder{series: s, grid: g, raw: &raw, marks: marks, regions: map[Organ]*region{}, parts: map[Organ]*part{}}, nil
}

// Reread sets where the voxels of the series are read from now on, for a caller
// that has opened the same series again.
func (f *Finder) Reread(r segment.SliceReader) { f.series.Reader = r }

// Find looks for an organ. The error is a *Refusal when it is not found.
func Find(ctx context.Context, s Series, organ Organ) (*Found, error) {
	if !slices.Contains(Organs(), organ) {
		return nil, ErrOrgan
	}
	f, err := NewFinder(ctx, s)
	if err != nil {
		return nil, err
	}
	return f.Find(ctx, organ)
}

// Find looks for an organ. The error is a *Refusal when it is not found.
func (f *Finder) Find(ctx context.Context, organ Organ) (*Found, error) {
	if find, known := groups[organ]; known {
		return f.part(ctx, organ, find)
	}
	if _, known := specs[organ]; !known {
		return nil, ErrOrgan
	}
	r := f.region(ctx, organ)
	if r.err != nil {
		return nil, r.err
	}
	return r.window.found(f.series, r.candidate), nil
}

// region returns the region of an organ, from an earlier search if there was one.
func (f *Finder) region(ctx context.Context, organ Organ) *region {
	if r := f.regions[organ]; r != nil {
		return r
	}
	r := &region{}
	r.window, r.candidate, r.err = f.search(ctx, organ)
	if ctx.Err() == nil {
		f.regions[organ] = r
	}
	return r
}

// search returns the region of an organ and the window it lies in.
func (f *Finder) search(ctx context.Context, organ Organ) (*window, *candidate, error) {
	at, err := f.frame(ctx, organ)
	if err != nil {
		return nil, nil, err
	}
	w := newWindow(f.grid, f.marks, at, organ)
	if w == nil {
		return nil, nil, refuse(ReasonOutsideRange, "the scan does not reach the place of the organ")
	}
	if organ == Gallbladder {
		liver := f.region(ctx, Liver)
		if liver.err != nil {
			return nil, nil, withoutLiver(liver.err)
		}
		w.besideLiver(liver.window, liver.candidate)
	}
	if organ == Stomach {
		w.fillGas()
	}
	for _, other := range w.spec.beside {
		r := f.region(ctx, other)
		if r.err == nil {
			w.leaveOut(r)
		} else if other == w.spec.needs {
			return nil, nil, withoutNeighbour(r.err)
		}
	}
	candidates, err := w.search(ctx)
	if err != nil {
		return nil, nil, err
	}
	if w.spec.mixed {
		candidates = w.unite(candidates)
	}
	best, err := w.choose(candidates)
	return w, best, err
}

// frame is what the places of an organ are measured from.
func (f *Finder) frame(ctx context.Context, organ Organ) (*frame, error) {
	if !specs[organ].pelvic {
		return f.marks.upper(), f.marks.low
	}
	h, err := f.findHips(ctx)
	if err != nil {
		return nil, err
	}
	at := h.middle()
	out := &frame{x: make([]float64, f.grid.NZ), y: make([]float64, f.grid.NZ), base: f.grid.cellAt(2, at[2])}
	for z := range out.x {
		out.x[z], out.y[z] = f.grid.cellAt(0, at[0]), f.grid.cellAt(1, at[1])
	}
	return out, nil
}

// findHips are the heads of the thigh bones; the error is a refusal without them.
func (f *Finder) findHips(ctx context.Context) (*hips, error) {
	if !f.soughtHips {
		found, err := f.raw.findHips(ctx, f.series, f.marks)
		if err != nil {
			return nil, err
		}
		f.hips, f.soughtHips = found, true
	}
	if f.hips == nil {
		return nil, refuse(ReasonOutsideRange, "the scan does not show both hip joints, from which the organs of the pelvis are searched")
	}
	return f.hips, nil
}

// withoutNeighbour is the refusal of an organ whose border is only known where
// the organ beside it was found.
func withoutNeighbour(err error) error {
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		return err
	}
	return refuse(refusal.Reason, "the organ beside it, from which it has to be told apart, was not found: %s", refusal.Message)
}

// leaveOut takes the cells of another organ out of the search.
func (w *window) leaveOut(r *region) {
	for i, in := range w.cellsOf(r) {
		w.soft[i] = w.soft[i] && !in
		w.start[i] = w.start[i] && w.soft[i]
	}
}

// cellsOf are the cells of another organ in this window, what it encloses
// included.
func (w *window) cellsOf(r *region) []bool {
	from := r.window
	set := from.SetOf(r.candidate.cells)
	from.FillHoles(set)
	out := make([]bool, len(w.values))
	for i, in := range set {
		if !in {
			continue
		}
		x, y, z := from.Place(i)
		if x, y, z = x+from.x0-w.x0, y+from.y0-w.y0, z+from.z0-w.z0; w.holds(x, y, z) {
			out[w.Index(x, y, z)] = true
		}
	}
	return out
}

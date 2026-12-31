package stonefacts

import (
	"context"
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/cells"
	"mddb/internal/segment"
)

// Collecting is the way from the focus through the outlined collecting system.
type Collecting struct {
	// Reason says why nothing was measured, NeckReason why the neck and the angle
	// were not.
	Reason     string `json:"reason,omitempty"`
	NeckReason string `json:"neckReason,omitempty"`
	// ToOutletMm is the way from the focus to where the renal pelvis becomes the
	// ureter.
	ToOutletMm *measured.Value `json:"toOutletMm"`
	// NeckWidthMm and NeckLengthMm are those of the narrow part between the calyx
	// of the focus and the renal pelvis.
	NeckWidthMm  *measured.Value `json:"neckWidthMm"`
	NeckLengthMm *measured.Value `json:"neckLengthMm"`
	// AngleDegrees is the angle between the axis of the calyx and that from the
	// renal pelvis down the ureter.
	AngleDegrees *measured.Value `json:"angleDegrees"`
	// Path leads from the focus to the outlet, Neck and Axes are the lines the
	// numbers were taken from.
	Path   []Vec   `json:"pathMm,omitempty"`
	Neck   []Vec   `json:"neckMm,omitempty"`
	Calyx  *[2]Vec `json:"calyxAxisMm,omitempty"`
	Ureter *[2]Vec `json:"ureterAxisMm,omitempty"`
}

// Reasons for missing measurements of the collecting system.
const (
	ReasonNoCollecting    = "the collecting system is not outlined"
	ReasonNotInCollecting = "the focus does not lie in the outlined collecting system"
	ReasonNoUreter        = "the outline does not show the start of the ureter"
	ReasonNotLower        = "given for a focus in the lower third"
	ReasonNoNeck          = "no narrow part between the calyx of the focus and the renal pelvis"
)

const (
	// ureterMm is how much of the ureter has to show beyond the renal pelvis.
	ureterMm = 10
	// neckWider is how much wider than its narrowest place the neck is at its ends.
	neckWider = 1.25
	// axisMm is the length of the ureter its axis is taken from.
	axisMm = 30
	// pathEvery is the distance of the places of a path in mm. Straight pieces
	// of that length smooth the steps between voxels.
	pathEvery = 3
)

// lumen is the outlined collecting system with the focus.
type lumen struct {
	geometry *trunk.Geometry
	grid     cells.Grid
	box      segment.Box
	set      []bool
	// radius is the distance from the wall in mm.
	radius []float64
	start  int // the cell of the focus
}

func collectingBox(g *trunk.Geometry, focus, system *segment.Mask) segment.Box {
	a, _ := focus.Bounds()
	b, _ := system.Bounds()
	join := func(a, b segment.Range, n int) segment.Range {
		return segment.Range{Start: max(0, min(a.Start, b.Start)-1), End: min(n, max(a.End, b.End)+1)}
	}
	return segment.Box{
		Slices: join(a.Slices, b.Slices, g.Dims.Slices), Rows: join(a.Rows, b.Rows, g.Dims.Rows), Columns: join(a.Columns, b.Columns, g.Dims.Columns),
	}
}

func newLumen(g *trunk.Geometry, n *region, focus, system *segment.Mask) (*lumen, bool) {
	l := &lumen{geometry: g, box: collectingBox(g, focus, system)}
	size := func(r segment.Range) int { return r.End - r.Start }
	l.grid = cells.Grid{
		NX: size(l.box.Columns), NY: size(l.box.Rows), NZ: size(l.box.Slices),
		Size: [3]float64{trunk.Length(g.Steps[2]), trunk.Length(g.Steps[1]), trunk.Length(g.Steps[0])},
	}
	all := make([]bool, l.grid.Count())
	for _, m := range [2]*segment.Mask{focus, system} {
		for _, v := range voxelsOf(m) {
			all[l.index(v)] = true
		}
	}
	// The voxel of the focus closest to its middle.
	middle, off := n.voxels[0], math.Inf(1)
	for _, v := range n.voxels {
		if d := trunk.Length(trunk.Minus(n.place(v), n.centre)); d < off {
			middle, off = v, d
		}
	}
	l.start = l.index(middle)
	connected := l.grid.Component(all, l.start)
	l.set = l.grid.SetOf(connected)
	if len(connected) < 2*len(n.voxels) {
		return nil, false
	}
	l.radius = make([]float64, len(l.set))
	half := (l.grid.Size[0] + l.grid.Size[1] + l.grid.Size[2]) / 6
	for i, d := range l.grid.Distances(l.set, true) {
		l.radius[i] = max(0, math.Sqrt(float64(d))-half)
	}
	return l, true
}

func (l *lumen) index(v segment.Voxel) int {
	return l.grid.Index(v.Column-l.box.Columns.Start, v.Row-l.box.Rows.Start, v.Slice-l.box.Slices.Start)
}

func (l *lumen) place(i int) Vec {
	x, y, z := l.grid.Place(i)
	return l.geometry.Place(float64(z+l.box.Slices.Start), float64(y+l.box.Rows.Start), float64(x+l.box.Columns.Start))
}

// collecting measures the way from the focus. sideways is 1 on the left side.
func collecting(ctx context.Context, g *trunk.Geometry, n *region, focus, system *segment.Mask, sideways float64, lower bool) (Collecting, error) {
	if system == nil || system.Count() == 0 {
		return Collecting{Reason: ReasonNoCollecting}, nil
	}
	l, ok := newLumen(g, n, focus, system)
	if !ok {
		return Collecting{Reason: ReasonNotInCollecting}, nil
	}
	medial := func(i, than int) bool { return sideways*(l.place(i)[0]-l.place(than)[0]) < 0 }
	pelvis := l.start
	for i, in := range l.set {
		if in && l.radius[i] > l.radius[pelvis] && medial(i, l.start) {
			pelvis = i
		}
	}
	fromPelvis, err := l.search(ctx, pelvis)
	if err != nil {
		return Collecting{}, err
	}
	tip := pelvis
	for i, in := range l.set {
		if in && fromPelvis.length[i] > fromPelvis.length[tip] && medial(i, pelvis) && l.place(i)[2] < l.place(pelvis)[2] {
			tip = i
		}
	}
	if pelvis == l.start || fromPelvis.length[tip] < l.radius[pelvis]+ureterMm {
		return Collecting{Reason: ReasonNoUreter}, nil
	}
	ureter := fromPelvis.path(tip)
	slices.Reverse(ureter) // from the pelvis down
	outlet := l.outlet(ureter)
	toPelvis := fromPelvis.path(l.start) // from the focus to the pelvis
	step := l.geometry.Largest()

	way := append(slices.Clone(toPelvis), ureter[1:outlet+1]...)
	c := Collecting{Path: l.line(way)}
	length := measured.New(lengthOf(c.Path), 0, measured.Even(basisVoxel, 2*step))
	c.ToOutletMm = &length
	if !lower {
		c.NeckReason = ReasonNotLower
		return c, nil
	}
	l.neck(&c, toPelvis, ureter, step)
	return c, nil
}

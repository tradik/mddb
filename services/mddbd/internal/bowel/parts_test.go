package bowel

import (
	"context"
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/trunk"
)

// searched is the state of an analysis of a small phantom, whose parts can be
// asked for what a whole phantom does not show.
func searched(t *testing.T) *analysis {
	t.Helper()
	ph := rough(normal())
	ph.tubes = ph.tubes[:1]
	a := &analysis{in: &Input{Series: ph.scan(), PatientPosition: "HFS"}}
	var err error
	if a.opts, err = (Options{}).resolve(); err != nil {
		t.Fatal(err)
	}
	if err = a.prepare(context.Background()); err == nil {
		err = a.search(context.Background())
	}
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// cell is the number of the cell a place in the scan lies in.
func (a *analysis) cell(p Vec) int32 {
	i, _ := a.at(p)
	return int32(i) // #nosec G115 -- a cell of the scene
}

func TestPartsOfTheScene(t *testing.T) {
	a := searched(t)
	beyond := at(0, 0, 5000)
	if _, ok := a.spotOf(beyond); ok {
		t.Error("a spot beyond the scan")
	}
	if _, ok := a.edgeFrom(at(-104, 0, -20), at(1, 0, 0)); ok {
		t.Error("an edge in the middle of gas")
	}
	if p, ok := a.edgeFrom(at(-104, 0, -20), at(0, 0, -400)); ok {
		t.Errorf("an edge at %v beyond the field", p)
	}
	if s := a.sharesOf(&traced{line: []Vec{beyond, beyond}}); s != (shares{}) {
		t.Errorf("shares %+v beyond the scan", s)
	}
	if v := a.regionMl(nil); v.Value != 0 || v.Uncertainty.High <= 0 {
		t.Errorf("volume %+v of nothing", v)
	}
	gasCell, wall := a.cell(at(-104, 0, -20)), a.cell(at(-130, 0, -20))
	if a.contentLike(int(gasCell)) {
		t.Error("gas is no content like water")
	}
	p := a.patchOf([]int32{gasCell}, 1)
	if p.innerOf(0) != -1 || p.innerOf(int(gasCell)) < 0 {
		t.Error("cells of a patch")
	}
	a.share(nil, []int32{gasCell}) // nothing to share among
	// A bulge that reaches into muscle and not into fat is none.
	pouch := pouch{cells: []int32{wall, wall + 1, wall + 2}}
	pouch.shape = a.shapeOf(pouch.cells)
	for i := range a.hu {
		a.hu[i] = 50
	}
	if a.pouchLike(&pouch, at(-104, 0, -20)) {
		t.Error("an outpouching without fat around it")
	}
	a.out.Fat.ReferenceHu = nil
	a.reviewFat()
	if len(a.out.PlacesToReview) != 0 {
		t.Error("fat compared with nothing")
	}
}

// Gas in a flat pocket close to other gas may belong to one stool, and a lump of
// fat between bubbles is none of it.
func TestGasBesideGas(t *testing.T) {
	a := searched(t)
	var flat []int32
	for x := -14.0; x <= 14; x += a.grid.Size[0] {
		for z := -14.0; z <= 14; z += a.grid.Size[2] {
			flat = append(flat, a.cell(at(x, -20, z)))
			for _, y := range []float64{-30, -10} {
				j, _ := a.at(at(x, y, z))
				a.hu[j] = airHu
			}
		}
	}
	p := pocket{cells: flat, shape: a.shapeOf(flat)}
	p.lining = lining{edge: 100, judged: 100}
	if where, reason := a.locationOf(&p, a.edgeCells(flat)); where != "" || reason != "" {
		t.Errorf("gas between other gas is taken for %s", where)
	}
	set := make([]bool, len(a.what))
	middle, _ := a.at(at(0, -20, -40))
	x0, y0, z0 := a.grid.Place(middle)
	for dx := -3; dx <= 3; dx++ {
		for dy := -3; dy <= 3; dy++ {
			set[a.grid.Index(x0+dx, y0+dy, z0)] = max(dx, -dx) == 3 || max(dy, -dy) == 3
		}
	}
	a.fillLumps(set)
	if set[middle] {
		t.Error("fat inside a ring of stool is taken for stool")
	}
}

// Thin gas is not followed, and nor is one without a section.
func TestThinLumen(t *testing.T) {
	a := searched(t)
	for i := range a.what {
		a.what[i] = other
	}
	for x := -50.0; x <= 50; x += a.grid.Size[0] {
		for z := -50.0; z <= 50; z += a.grid.Size[2] {
			i, _ := a.at(at(x, -20, z))
			a.what[i] = gas
		}
	}
	all, err := a.trace(context.Background())
	if err != nil || len(all) != 0 {
		t.Errorf("%d segments in a sheet, %v", len(all), err)
	}
}

func TestColumnWithoutBone(t *testing.T) {
	a := searched(t)
	r := *a.ring
	r.valid = append([]bool(nil), r.valid...)
	r.valid[0] = false
	for i := range r.Values {
		r.Values[i] = 0
	}
	c := newColumn(&r, nil)
	if x, front := c.at(r.Height(5)); x != r.centre[5][0] || front != r.centre[5][1]+20 {
		t.Errorf("the column lies at %v, %v", x, front)
	}
	if x, _ := c.at(1e6); x != c.x[len(c.x)-1] {
		t.Errorf("above the scan the column lies at %v", x)
	}
	if low, _ := r.corners(); low[2] <= r.Height(0) {
		t.Errorf("the corners hold a plane without a trunk")
	}
}

func TestSmallHelpers(t *testing.T) {
	if unit(Vec{}) != (Vec{}) {
		t.Error("a direction of nothing")
	}
	if n := (surrounding{}).noise(); n != 0 {
		t.Errorf("noise %v of nothing", n)
	}
	line := []Vec{at(0, 0, 0), at(0, 0, 10)}
	if pointAt(line, lengths(line), 4) != at(0, 0, 4) || pointAt(line, lengths(line), 11) != line[1] {
		t.Error("places on a line")
	}
	ph := coarse(normal())
	ph.lying = bodyphantom.Coronal
	g, err := trunk.NewGeometry(ph.scan())
	if err != nil {
		t.Fatal(err)
	}
	if down, basis := gravity(g, ""); down != at(0, 1, 0) || basis != GravityAssumed {
		t.Errorf("gravity %v by %s", down, basis)
	}
	if v := quantile(nil, 0.5); !math.IsNaN(v) {
		t.Errorf("median %v of nothing", v)
	}
}

// The wider of two ends that face each other is named, whichever comes first.
func TestChangesOfFacingEnds(t *testing.T) {
	drawn := func(from, calibre float64) *traced {
		one := &traced{class: ClassUndetermined}
		for k := range 6 {
			one.sections = append(one.sections, section{centre: at(from+5*float64(k), 0, 0), calibre: calibre})
		}
		one.spots = make([]spot, len(one.sections))
		return one
	}
	narrow, wide := drawn(0, 15), drawn(40, 70)
	a := &analysis{opts: Options{LargeBowelCalibreMm: 60}}
	for _, c := range []struct {
		order  []*traced
		number int
	}{{[]*traced{narrow, wide}, 1}, {[]*traced{wide, narrow}, 0}} {
		a.traced = c.order
		if all := a.changes(); len(all) != 1 || all[0].segment != c.number || all[0].wide != 70 || all[0].narrow != 15 || !all[0].between {
			t.Errorf("changes %+v", all)
		}
	}
}

// Without a segment the fat close to gas belongs to none, and a region beside a patch
// has no width in it.
func TestNoSegmentAround(t *testing.T) {
	a := searched(t)
	around, elsewhere := a.fatAround(nil, make([]int16, len(a.what)))
	if len(around) != 0 || len(elsewhere) == 0 {
		t.Errorf("%d segments and %d cells of fat elsewhere", len(around), len(elsewhere))
	}
	var lumen []int32
	for i, in := range a.lumens() {
		if in {
			lumen = append(lumen, int32(i))
		}
	}
	p := a.patchOf(lumen[:1], 1)
	if got := p.radiusAt(a.place(int(lumen[len(lumen)-1]))); got != leastRadiusMm {
		t.Errorf("the radius beside the patch is %v", got)
	}
}

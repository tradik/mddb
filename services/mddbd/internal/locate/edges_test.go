package locate

import (
	"context"
	"errors"
	"testing"

	"mddb/internal/cells"
	"mddb/internal/phantom"
	"mddb/internal/segment"
)

func TestGridBytes(t *testing.T) {
	dims := segment.Dims{Slices: 100, Rows: 512, Columns: 512}
	fine := GridBytes(dims, segment.Spacing{Slice: 1.25, Row: 0.8, Column: 0.8})
	coarse := GridBytes(dims, segment.Spacing{Slice: 5, Row: 0.8, Column: 0.8})
	unknown := GridBytes(dims, segment.Spacing{})
	long := GridBytes(segment.Dims{Slices: 2000, Rows: 512, Columns: 512}, segment.Spacing{Slice: 0.5, Row: 0.8, Column: 0.8})
	if fine != 50*170*170*keptPerCell+100*256*256*bytesPerBoneCell+2*512*512 || coarse >= fine || unknown <= fine || long >= 600<<20 {
		t.Errorf("%d %d %d %d", fine, coarse, unknown, long)
	}
}

// A scan of less than an adult's trunk, and gas in the bowel.
func TestFindInUnusualScans(t *testing.T) {
	short := phantom.Plain()
	short.Low, short.High = 0, 50
	if reason, _ := reasonOf(t, scan(short, phantom.Supine, 5, 5), Liver); reason != ReasonNotAbdomen {
		t.Errorf("50 mm of a trunk: %q", reason)
	}
	gas := phantom.Plain()
	gas.Extra = func(x, y, z float64) (float64, bool) {
		return -900, phantom.Ellipsoid{Centre: [3]float64{0, -100, -140}, Radius: [3]float64{60, 30, 25}}.Holds(x, y, z)
	}
	if _, err := Find(t.Context(), scan(gas, phantom.Supine, 5, 5), LeftKidney); err != nil {
		t.Errorf("with gas in the bowel: %v", err)
	}
}

// The voxels at the far end that fill no cell belong to none.
func TestVoxelsBeyondTheLastCell(t *testing.T) {
	s := scan(phantom.Plain(), phantom.Supine, 5, 5)
	s.Dims = segment.Dims{Slices: 17, Rows: 17, Columns: 17}
	s.Spacing = segment.Spacing{Slice: 1.25, Row: 1.25, Column: 1.25}
	s.Reader = &phantom.Scan{Rows: 17, Columns: 17, Values: make([]int16, 17*17*17)}
	g, err := newGrid(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	w := &window{grid: g}
	all := make([]bool, len(g.values))
	for i := range all {
		all[i] = true
	}
	if got := w.voxels(s.Dims, all).Count(); g.NX != 8 || got != 16*16*16 {
		t.Errorf("%d cells along x, %d voxels", g.NX, got)
	}
}

func TestWindowBesideTheBody(t *testing.T) {
	g := &grid{Grid: cells.Grid{NX: 8, NY: 8, NZ: 8, Size: [3]float64{2.5, 2.5, 2.5}}, values: make([]int16, 512)}
	marks := &landmarks{body: make([]bool, 512), spineX: make([]float64, 8), spineY: make([]float64, 8), pelvisTop: -1}
	f := &Finder{grid: g, marks: marks, regions: map[Organ]*region{}}
	_, _, err := f.search(t.Context(), Gallbladder)
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Reason != ReasonOutsideRange {
		t.Error(err)
	}
}

func TestAveragerPassesOnErrors(t *testing.T) {
	s := scan(phantom.Plain(), phantom.Supine, 5, 5)
	broken := errors.New("broken")
	s.Reader = failing{s.Reader, 0, broken}
	m, _, _, err := newMapping(s, cellMm)
	if err != nil {
		t.Fatal(err)
	}
	if err := newAverager(s, m).ReadSlice(t.Context(), 0, make([]int16, s.Dims.Rows*s.Dims.Columns)); !errors.Is(err, broken) {
		t.Error(err)
	}
	if err := withoutLiver(context.Canceled); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestEigenvaluesOfABall(t *testing.T) {
	if e := eigenvalues([3][3]float64{{4, 0, 0}, {0, 4, 0}, {0, 0, 4}}); e != [3]float64{4, 4, 4} {
		t.Error(e)
	}
}

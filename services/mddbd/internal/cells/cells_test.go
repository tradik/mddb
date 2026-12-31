package cells

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func newTestGrid(nx, ny, nz int) (*Grid, []bool) {
	g := &Grid{NX: nx, NY: ny, NZ: nz, Size: [3]float64{1, 2, 3}}
	return g, make([]bool, g.Count())
}

// Distances agree with the search over all cells.
func TestDistancesAreExact(t *testing.T) {
	g, set := newTestGrid(9, 7, 6)
	random := rand.New(rand.NewPCG(3, 4)) // #nosec G404 -- reproducible test data
	for i := range set {
		set[i] = random.Float64() < 0.06
	}
	for i, got := range g.Distances(set, false) {
		x, y, z := g.Place(i)
		best := math.Inf(1)
		for j, in := range set {
			if in {
				x2, y2, z2 := g.Place(j)
				dx, dy, dz := float64(x-x2)*g.Size[0], float64(y-y2)*g.Size[1], float64(z-z2)*g.Size[2]
				best = min(best, dx*dx+dy*dy+dz*dz)
			}
		}
		if math.Abs(float64(got)-best) > 1e-3 {
			t.Fatalf("cell %d: %g, want %g", i, got, best)
		}
	}
	if g.CellVolume() != 6 {
		t.Error(g.CellVolume())
	}
}

func TestPartsOfASet(t *testing.T) {
	g, set := newTestGrid(8, 5, 3)
	for x := range 3 {
		set[g.Index(x, 1, 1)] = true
	}
	set[g.Index(7, 4, 2)] = true
	if parts := g.Components(slices.Clone(set), 2); len(parts) != 1 || len(parts[0]) != 3 {
		t.Errorf("%v", parts)
	}
	most := g.Largest(slices.Clone(set))
	if len(most) != 3 || !g.SetOf(most)[g.Index(1, 1, 1)] {
		t.Errorf("%v", most)
	}
}

func TestHolesAndGaps(t *testing.T) {
	g := &Grid{NX: 15, NY: 15, NZ: 15, Size: [3]float64{1, 1, 1}}
	shell := make([]bool, g.Count())
	for i := range shell {
		x, y, z := g.Place(i)
		d := math.Sqrt(float64((x-7)*(x-7) + (y-7)*(y-7) + (z-7)*(z-7)))
		shell[i] = d <= 4 && d > 2
	}
	filled := slices.Clone(shell)
	g.FillHoles(filled)
	if !filled[g.Index(7, 7, 7)] || filled[g.Index(0, 0, 0)] {
		t.Error("the hole of a shell")
	}
	// Open towards one side: no hole any more, but a gap that closing fills.
	for x := 8; x < 15; x++ {
		shell[g.Index(x, 7, 7)] = false
	}
	open := slices.Clone(shell)
	g.FillHoles(open)
	if open[g.Index(7, 7, 7)] {
		t.Error("a cavity with an opening is no hole")
	}
	if closed := g.Close(shell, 2.5); !closed[g.Index(7, 7, 7)] || closed[g.Index(13, 7, 7)] {
		t.Error("closing")
	}
	slice := make([]bool, g.Count())
	for i := range slice {
		x, y, z := g.Place(i)
		slice[i] = z == 0 && max(x, y) <= 4 && min(x, y) >= 2 && (x != 3 || y != 3)
	}
	g.FillSlices(slice)
	if !g.Layer(slice, 0)[3*15+3] {
		t.Error("a hole of a slice on the border of the grid")
	}
}

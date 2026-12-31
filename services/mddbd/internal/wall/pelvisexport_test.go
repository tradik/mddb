package wall

import (
	"math"
	"testing"

	"mddb/internal/bodycomp/trunk"
)

func TestFindPelvis(t *testing.T) {
	planesOf := func(low, high float64) *trunk.Planes {
		t.Helper()
		s := (&phantom{low: low, high: high, fat: 25, noise: 10, between: 16, pelvis: true}).scan(supine, usual, wide)
		g, err := trunk.NewGeometry(s)
		if err != nil {
			t.Fatal(err)
		}
		p, err := trunk.NewPlanes(t.Context(), s, g, trunk.Everything)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p, ok := FindPelvis(planesOf(-20, 130))
	if !ok || p.Heads[0][0] >= p.Middle || p.Heads[1][0] <= p.Middle || math.Abs(p.Heads[0][2]-p.Heads[1][2]) > 8 || p.Spines[0][2] <= p.Heads[0][2] || p.FatHu >= p.MuscleHu {
		t.Errorf("pelvis %+v, %v", p, ok)
	}
	if _, ok := FindPelvis(planesOf(130, 180)); ok {
		t.Error("a pelvis in a scan of the belly")
	}
	empty := planesOf(130, 180)
	for i := range empty.Values {
		empty.Values[i] = -1000
	}
	if _, ok := FindPelvis(empty); ok {
		t.Error("a pelvis in air")
	}
}

package mesh

import (
	"context"
	"math"
	"testing"
)

const (
	insideValue  = 1000
	outsideHU    = -1000
	testMin      = 0
	testMax      = 2000
	anyTolerance = 1e-3
)

// field is a synthetic scene: the value at a point in grid millimetres, x along
// a row, y along a column, z along the stack.
type field func(x, y, z float64) int16

// scene serves a field as a volume and records what Build reads.
type scene struct {
	geometry Geometry
	value    field
	reads    []int
	before   func(index int) error
}

func (s *scene) ReadSlice(_ context.Context, index int, dst []int16) error {
	s.reads = append(s.reads, index)
	if s.before != nil {
		if err := s.before(index); err != nil {
			return err
		}
	}
	g := &s.geometry
	z := g.Positions[index] - g.Positions[0]
	for r := range g.Rows {
		for c := range g.Cols {
			dst[r*g.Cols+c] = s.value(float64(c)*g.ColSpacing, float64(r)*g.RowSpacing, z)
		}
	}
	return nil
}

func (s *scene) volume() Volume { return Volume{Geometry: s.geometry, Slices: s} }

// axial is a geometry with axis-aligned directions and even slices.
func axial(side, slices int, inPlane, distance float64) Geometry {
	g := Geometry{
		Rows: side, Cols: side, RowSpacing: inPlane, ColSpacing: inPlane,
		RowDirection: Vec3{1, 0, 0}, ColDirection: Vec3{0, 1, 0}, Normal: Vec3{0, 0, 1},
	}
	for k := range slices {
		g.Positions = append(g.Positions, float64(k)*distance)
	}
	return g
}

// ball falls linearly from insideValue to outsideHU over ramp mm around radius,
// as the partial volume effect does; the surface at value 0 is the radius.
func ball(centre Vec3, radius, ramp float64) field {
	return func(x, y, z float64) int16 {
		d := sub(Vec3{x, y, z}, centre)
		return int16(max(-1, min(1, (radius-math.Sqrt(dot(d, d)))/ramp)) * insideValue)
	}
}

// cuboid is insideValue where low ≤ point ≤ high, sharp-edged.
func cuboid(low, high Vec3) field {
	return func(x, y, z float64) int16 {
		for i, v := range (Vec3{x, y, z}) {
			if v < low[i] || v > high[i] {
				return outsideHU
			}
		}
		return insideValue
	}
}

func interval(low, high int) Options { return Options{Min: low, Max: high} }

// build runs Build and applies the checks every mesh must pass.
func build(t *testing.T, s *scene, opts Options) (Mesh, Report) {
	t.Helper()
	m, report, err := Build(t.Context(), s.volume(), opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	checkMesh(t, m, report)
	return m, report
}

func checkMesh(t *testing.T, m Mesh, report Report) {
	t.Helper()
	if report.Triangles != len(m.Indices)/3 || report.Vertices != len(m.Positions)/3 {
		t.Fatalf("report counts %d/%d, mesh has %d/%d", report.Triangles, report.Vertices, len(m.Indices)/3, len(m.Positions)/3)
	}
	if err := m.check(); err != nil {
		t.Fatal(err)
	}
	used := make([]bool, report.Vertices)
	directed := make(map[[2]uint32]int, len(m.Indices))
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		a, b, c := m.position(tri[0]), m.position(tri[1]), m.position(tri[2])
		if n := cross(sub(b, a), sub(c, a)); dot(n, n) == 0 {
			t.Fatalf("triangle %d is degenerate: %v %v %v", i/3, a, b, c)
		}
		for j := range tri {
			used[tri[j]] = true
			directed[[2]uint32{tri[j], tri[(j+1)%3]}]++
		}
	}
	for edge, count := range directed {
		if count != 1 || directed[[2]uint32{edge[1], edge[0]}] != 1 {
			t.Fatalf("edge %v is not shared by exactly two opposite triangles", edge)
		}
	}
	for v, ok := range used {
		if !ok {
			t.Fatalf("vertex %d belongs to no triangle", v)
		}
		x, y, z := float64(m.Normals[3*v]), float64(m.Normals[3*v+1]), float64(m.Normals[3*v+2])
		if length := math.Sqrt(x*x + y*y + z*z); math.Abs(length-1) > 1e-5 {
			t.Fatalf("normal %d has length %g", v, length)
		}
	}
	if report.Triangles > 0 && report.MeshVolumeMm3 <= 0 {
		t.Fatalf("volume %g: the surface faces inwards", report.MeshVolumeMm3)
	}
}

// within fails unless got is within the relative tolerance of want.
func within(t *testing.T, what string, got, want, tolerance float64) {
	t.Helper()
	deviation := (got - want) / want
	t.Logf("%s: %.3f, exact %.3f (%+.2f%%)", what, got, want, 100*deviation)
	if math.Abs(deviation) > tolerance {
		t.Errorf("%s = %g, want %g within %g%%", what, got, want, 100*tolerance)
	}
}

func near(t *testing.T, what string, got [3]float32, want Vec3, tolerance float64) {
	t.Helper()
	for i := range want {
		if math.Abs(float64(got[i])-want[i]) > tolerance {
			t.Errorf("%s = %v, want %v within %g", what, got, want, tolerance)
			return
		}
	}
}

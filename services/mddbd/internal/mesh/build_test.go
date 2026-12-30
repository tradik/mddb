package mesh

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func sphereVolume(r float64) float64 { return 4 * math.Pi / 3 * r * r * r }

func TestSphereVolumeAndAreaTightenWithResolution(t *testing.T) {
	const radius = 20.0
	for _, tc := range []struct{ spacing, volume, area float64 }{
		{2, 0.02, 0.02},
		{0.5, 0.0015, 0.0025},
	} {
		side := int(50/tc.spacing) + 1
		s := &scene{geometry: axial(side, side, tc.spacing, tc.spacing), value: ball(Vec3{25, 25, 25}, radius, 2*tc.spacing)}
		m, report := build(t, s, interval(testMin, testMax))
		within(t, "volume", report.MeshVolumeMm3, sphereVolume(radius), tc.volume)
		within(t, "voxel volume", report.VoxelVolumeMm3, sphereVolume(radius), 0.02)
		within(t, "area", report.AreaMm2, 4*math.Pi*radius*radius, tc.area)
		near(t, "low corner", m.BoundsMin, Vec3{5, 5, 5}, tc.spacing/4)
		near(t, "high corner", m.BoundsMax, Vec3{45, 45, 45}, tc.spacing/4)
		if report.Open || report.TriangleLimitActed || report.InPlaneFactor != 1 || report.SliceFactor != 1 || report.SlicesUsed != side {
			t.Errorf("report = %+v", report)
		}
		for v := 0; v < len(m.Positions); v += 3 {
			outward := sub(m.position(uint32(v/3)), Vec3{25, 25, 25}) // #nosec G115 -- small test mesh
			normal := Vec3{float64(m.Normals[v]), float64(m.Normals[v+1]), float64(m.Normals[v+2])}
			if cos := dot(outward, normal) / math.Sqrt(dot(outward, outward)); cos < 0.85 {
				t.Fatalf("normal at %v deviates: cos %g", outward, cos)
			}
		}
	}
}

func TestBoxVolumeAndAreaTightenWithResolution(t *testing.T) {
	// Samples sit half a voxel inside the faces, so the walls fall on 10 and 40.
	for _, tc := range []struct{ spacing, volume, area float64 }{
		{2, 0.02, 0.07},
		{0.5, 0.002, 0.02},
	} {
		side := int(50 / tc.spacing)
		low, high := 10+tc.spacing/2-anyTolerance, 40-tc.spacing/2+anyTolerance
		s := &scene{geometry: axial(side, side, tc.spacing, tc.spacing)}
		s.geometry.Origin = Vec3{tc.spacing / 2, tc.spacing / 2, tc.spacing / 2}
		inner := cuboid(Vec3{low, low, low}, Vec3{high, high, high})
		s.value = func(x, y, z float64) int16 {
			return inner(x+tc.spacing/2, y+tc.spacing/2, z+tc.spacing/2)
		}
		m, report := build(t, s, interval(testMin, testMax))
		within(t, "volume", report.MeshVolumeMm3, 27000, tc.volume)
		within(t, "voxel volume", report.VoxelVolumeMm3, 27000, 1e-9)
		within(t, "area", report.AreaMm2, 5400, tc.area)
		near(t, "low corner", m.BoundsMin, Vec3{10, 10, 10}, 0.01)
		near(t, "high corner", m.BoundsMax, Vec3{40, 40, 40}, 0.01)
	}
}

func TestAnisotropicSpacingKeepsPhysicalSize(t *testing.T) {
	const radius = 20.0
	centre := Vec3{25, 26, 27}
	s := &scene{geometry: axial(76, 22, 0.7, 2.5), value: ball(centre, radius, 2.5)}
	m, report := build(t, s, interval(testMin, testMax))
	within(t, "volume", report.MeshVolumeMm3, sphereVolume(radius), 0.01)
	within(t, "area", report.AreaMm2, 4*math.Pi*radius*radius, 0.01)
	near(t, "low corner", m.BoundsMin, sub(centre, Vec3{radius, radius, radius}), 0.5)
}

func TestRowAndColumnSpacingAreNotSwapped(t *testing.T) {
	g := axial(40, 20, 1, 1)
	g.Rows, g.RowSpacing, g.ColSpacing = 30, 2, 1
	s := &scene{geometry: g, value: cuboid(Vec3{10, 20, 5}, Vec3{19, 38, 14})}
	m, _ := build(t, s, interval(testMin, testMax))
	near(t, "low corner", m.BoundsMin, Vec3{9.5, 19, 4.5}, 0.01)
	near(t, "high corner", m.BoundsMax, Vec3{19.5, 39, 14.5}, 0.01)
}

// oblique returns directions turned about two axes.
func oblique() (row, col, normal Vec3) {
	sinA, cosA := math.Sincos(0.5)
	sinB, cosB := math.Sincos(0.3)
	row = Vec3{cosA, sinA, 0}
	col = Vec3{-sinA * cosB, cosA * cosB, sinB}
	return row, col, cross(row, col)
}

func TestObliqueReversedAndMirroredStacks(t *testing.T) {
	const radius = 12.0
	row, col, normal := oblique()
	negative := Vec3{-normal[0], -normal[1], -normal[2]}
	for name, tc := range map[string]struct {
		normal  Vec3
		reverse bool
	}{
		"oblique":           {normal, false},
		"reversed":          {normal, true},
		"mirrored":          {negative, false},
		"mirrored reversed": {negative, true},
	} {
		t.Run(name, func(t *testing.T) {
			g := axial(40, 40, 1, 1)
			g.Origin = Vec3{-120, 45, -900}
			g.RowDirection, g.ColDirection, g.Normal = row, col, tc.normal
			if tc.reverse {
				slices.Reverse(g.Positions)
			}
			along := 17.0
			if tc.reverse {
				along = -along
			}
			s := &scene{geometry: g, value: ball(Vec3{19, 20, along}, radius, 1.5)}
			m, report := build(t, s, interval(testMin, testMax))
			within(t, "volume", report.MeshVolumeMm3, sphereVolume(radius), 0.01)
			want := g.world(19, 20, along)
			for v := range report.Vertices {
				d := sub(m.position(uint32(v)), want) // #nosec G115 -- small test mesh
				if r := math.Sqrt(dot(d, d)); math.Abs(r-radius) > 0.1 {
					t.Fatalf("vertex %d lies %g mm from the expected centre, want %g", v, r, radius)
				}
			}
		})
	}
}

func TestShellHasInnerAndOuterWall(t *testing.T) {
	// Values rise by 100 per mm towards the centre: 500 lies at 15 mm, 1000 at 10.
	s := &scene{geometry: axial(45, 45, 1, 1), value: func(x, y, z float64) int16 {
		d := math.Sqrt((x-22)*(x-22) + (y-22)*(y-22) + (z-22)*(z-22))
		return int16(2000 - 100*d)
	}}
	_, report := build(t, s, interval(500, 1000))
	within(t, "volume", report.MeshVolumeMm3, sphereVolume(15)-sphereVolume(10), 0.01)
	within(t, "area", report.AreaMm2, 4*math.Pi*(15*15+10*10), 0.01)
}

func TestIntervalIncludesBothBounds(t *testing.T) {
	values := []int16{-1, 0, 5, 10, 11}
	s := &scene{geometry: axial(5, 2, 1, 1), value: func(x, _, _ float64) int16 { return values[int(x)] }}
	_, report := build(t, s, interval(0, 10))
	if report.Voxels != 3*5*2 {
		t.Errorf("voxels = %d, want 30", report.Voxels)
	}
}

func TestObjectCutByTheEdgeIsOpenAndFlat(t *testing.T) {
	everything := func(_, _, _ float64) int16 { return insideValue }
	s := &scene{geometry: axial(20, 10, 1, 3), value: everything}
	m, report := build(t, s, interval(testMin, testMax))
	if !report.Open {
		t.Error("a filled volume must be reported as open")
	}
	near(t, "low corner", m.BoundsMin, Vec3{-0.5, -0.5, -1.5}, anyTolerance)
	near(t, "high corner", m.BoundsMax, Vec3{19.5, 19.5, 28.5}, anyTolerance)
	within(t, "volume", report.MeshVolumeMm3, report.VoxelVolumeMm3, 0.02)

	inPlaneOnly := &scene{geometry: axial(20, 10, 1, 1), value: cuboid(Vec3{0, 5, 3}, Vec3{5, 10, 6})}
	if _, report := build(t, inPlaneOnly, interval(testMin, testMax)); !report.Open {
		t.Error("a region at the side of the slice must be reported as open")
	}
}

func TestBoxRestrictsRegion(t *testing.T) {
	s := &scene{geometry: axial(30, 30, 1, 1), value: func(_, _, _ float64) int16 { return insideValue }}
	opts := interval(testMin, testMax)
	opts.Box = Box{Slices: Range{4, 9}, Rows: Range{10, 20}, Cols: Range{0, 7}}
	m, report := build(t, s, opts)
	near(t, "low corner", m.BoundsMin, Vec3{-0.5, 9.5, 3.5}, anyTolerance)
	near(t, "high corner", m.BoundsMax, Vec3{6.5, 19.5, 8.5}, anyTolerance)
	if report.Voxels != 5*10*7 || report.SlicesUsed != 5 || !slices.Equal(s.reads, []int{4, 5, 6, 7, 8}) {
		t.Errorf("voxels %d, slices %v", report.Voxels, s.reads)
	}
}

func TestMissingSliceIsNotBridged(t *testing.T) {
	g := axial(20, 21, 1, 1)
	g.Positions = slices.Delete(g.Positions, 10, 11)
	column := cuboid(Vec3{5, 5, -1}, Vec3{14, 14, 100})
	m, report := build(t, &scene{geometry: g, value: column}, interval(testMin, testMax))
	if len(report.Gaps) != 1 || report.Gaps[0] != (Gap{AfterSlice: 9, DistanceMm: 2, Cut: true}) || !report.Open {
		t.Fatalf("gaps = %+v, open %v", report.Gaps, report.Open)
	}
	for i := 2; i < len(m.Positions); i += 3 {
		if z := m.Positions[i]; z > 9.5+anyTolerance && z < 10.5-anyTolerance {
			t.Fatalf("vertex at z = %g inside the gap", z)
		}
	}
	within(t, "voxel volume", report.VoxelVolumeMm3, 100*20, 1e-9)
	within(t, "volume", report.MeshVolumeMm3, 100*20, 0.05)

	away := &scene{geometry: g, value: cuboid(Vec3{5, 5, 2}, Vec3{14, 14, 6})}
	if _, report := build(t, away, interval(testMin, testMax)); report.Open || report.Gaps[0].Cut {
		t.Errorf("a region away from the gap must stay whole: %+v", report)
	}

	opts := interval(testMin, testMax)
	opts.GapTolerance = 2
	if _, report := build(t, &scene{geometry: g, value: column}, opts); len(report.Gaps) != 0 {
		t.Errorf("a distance within the tolerance is no gap: %+v", report.Gaps)
	}
}

func TestIrregularSpacingWithinTolerance(t *testing.T) {
	g := axial(50, 0, 1, 1)
	for z, k := 0.0, 0; z < 50; k++ {
		g.Positions = append(g.Positions, z)
		z += []float64{1, 1.3, 0.8}[k%3]
	}
	_, report := build(t, &scene{geometry: g, value: ball(Vec3{25, 25, 25}, 20, 1.5)}, interval(testMin, testMax))
	within(t, "volume", report.MeshVolumeMm3, sphereVolume(20), 0.005)
	within(t, "voxel volume", report.VoxelVolumeMm3, sphereVolume(20), 0.005)
	if len(report.Gaps) != 0 {
		t.Errorf("gaps = %+v", report.Gaps)
	}
}

func TestNoVoxelInIntervalGivesEmptyMesh(t *testing.T) {
	s := &scene{geometry: axial(20, 5, 1, 1), value: func(_, _, _ float64) int16 { return outsideHU }}
	m, report := build(t, s, interval(testMin, testMax))
	if len(m.Indices) != 0 || report.Voxels != 0 || report.Open || report.MeshVolumeMm3 != 0 || report.AreaMm2 != 0 {
		t.Errorf("mesh %+v, report %+v", m, report)
	}
}

// TestNoiseIsWatertight covers the ambiguous cases, which smooth shapes hardly
// ever produce.
func TestNoiseIsWatertight(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- reproducible test data
	for _, high := range []int{100, 0, -100} {
		s := &scene{geometry: axial(24, 24, 0.5, 0.5), value: func(_, _, _ float64) int16 {
			return int16(random.IntN(400) - 200) // #nosec G115 -- -200..199
		}}
		s.geometry.Origin = Vec3{-300, 250, 1200}
		_, report := build(t, s, interval(-150, high))
		if report.Triangles < 1000 {
			t.Errorf("only %d triangles", report.Triangles)
		}
	}
}

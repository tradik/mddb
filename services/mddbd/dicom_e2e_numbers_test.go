package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"testing"

	"mddb/internal/imgcompare"
)

// The steps of the end-to-end test that check numbers: the expected ones are
// computed here from the synthetic values.

// e2eCount counts the values with low <= v < high.
func e2eCount(values []float64, low, high float64) int64 {
	var n int64
	for _, v := range values {
		if v >= low && v < high {
			n++
		}
	}
	return n
}

func e2eMeasure(t *testing.T, e *e2eEnv, _ string) {
	c := e2eHistory[2]
	values := c.values()
	var sum, squares float64
	for _, v := range values {
		sum += v
	}
	mean := sum / float64(len(values))
	for _, v := range values {
		squares += (v - mean) * (v - mean)
	}
	slices.Sort(values)

	var got dicomMeasureResponse
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/measure", fmt.Sprintf(`{"collection":"scans","key":%q}`, c.key()), &got)
	if got.Voxels != int64(len(values)) || got.Padding != 0 || got.Unit != "HU" || got.StudyDate != c.date || got.VoxelVolumeMm3 == nil ||
		math.Abs(*got.VoxelVolumeMm3-e2eVoxelMm3) > 1e-9 || got.Statistics == nil {
		t.Fatalf("%+v", got)
	}
	st := got.Statistics
	if st.Min != -1000 || st.Max != 500 || math.Abs(st.Mean-mean) > 1e-6 || math.Abs(st.StdDev-math.Sqrt(squares/float64(len(values)))) > 0.05 {
		t.Errorf("statistics %+v, want mean %g, deviation %g", st.Statistics, mean, math.Sqrt(squares/float64(len(values))))
	}
	for name, p := range map[string][2]float64{"p1": {st.Percentiles.P1, 0.01}, "p75": {st.Percentiles.P75, 0.75}, "p99": {st.Percentiles.P99, 0.99}} {
		if want := values[int(p[1]*float64(len(values)))]; math.Abs(p[0]-want) > 1 {
			t.Errorf("%s: %g, want %g", name, p[0], want)
		}
	}
	defaults := imgcompare.DefaultIntervals()
	if len(got.Intervals) != len(defaults) {
		t.Fatalf("%d intervals", len(got.Intervals))
	}
	for i, m := range got.Intervals {
		n := e2eCount(values, defaults[i].Min, defaults[i].Max)
		if m.Interval != defaults[i] || m.Voxels != n || m.VolumeMm3 == nil || math.Abs(*m.VolumeMm3-float64(n)*e2eVoxelMm3) > 1e-6 {
			t.Errorf("%+v, want %d voxels", m, n)
		}
	}

	// Only the cuboid, half of its slices.
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/measure", fmt.Sprintf(`{"collection":"scans","key":%q,"slices":{"start":8,"end":12},`+
		`"box":{"rows":{"start":12,"end":20},"columns":{"start":10,"end":18}},"intervals":[{"min":500,"max":501}]}`, c.key()), &got)
	if got.Voxels != 4*64 || len(got.Intervals) != 1 || got.Intervals[0].Voxels != 2*64 {
		t.Errorf("a part: %+v", got)
	}
	e.want(http.StatusConflict, http.MethodPost, "/v1/dicom/measure", fmt.Sprintf(`{"collection":"scans","key":%q}`, e2eLossless.key()), nil)
}

// e2eGLB is what the test reads of a GLB: the container is taken apart by hand,
// not with the package that wrote it.
type e2eGLB struct {
	Asset struct {
		Version string
		Extras  struct {
			SeriesKey string
			Report    struct {
				Voxels, Triangles int
				Open              bool
			}
		}
	}
	Meshes []struct {
		Primitives []struct {
			Attributes struct{ POSITION int }
			Indices    int
		}
	}
	Accessors []struct {
		Count    int
		Min, Max []float64
	}
}

func e2eReadGLB(t *testing.T, data []byte) e2eGLB {
	t.Helper()
	if len(data) < 20 || string(data[:4]) != "glTF" || string(data[16:20]) != "JSON" {
		t.Fatalf("no GLB: %.40q", data)
	}
	version, length := binary.LittleEndian.Uint32(data[4:]), binary.LittleEndian.Uint32(data[8:])
	jsonEnd := 20 + int(binary.LittleEndian.Uint32(data[12:]))
	if version != 2 || int(length) != len(data) || jsonEnd+8 > len(data) || string(data[jsonEnd+4:jsonEnd+7]) != "BIN" {
		t.Fatalf("version %d, length %d of %d, JSON to %d", version, length, len(data), jsonEnd)
	}
	var glb e2eGLB
	if err := json.Unmarshal(data[20:jsonEnd], &glb); err != nil {
		t.Fatal(err)
	}
	return glb
}

// e2eSurface builds the surface of the cuboid and checks its place in metres.
func e2eSurface(t *testing.T, e *e2eEnv, _ string) {
	c := e2eHistory[0]
	reply := e.want(http.StatusOK, http.MethodGet, "/v1/dicom/surface?collection=scans&huMin=300&huMax=3071&key="+c.key(), "", nil)
	if got := reply.header.Get("Content-Type"); got != "model/gltf-binary" {
		t.Errorf("content type %q", got)
	}
	glb := e2eReadGLB(t, reply.body)
	report := glb.Asset.Extras.Report
	if glb.Asset.Version != "2.0" || glb.Asset.Extras.SeriesKey != c.key() || report.Voxels != e2eCuboidVoxels || report.Open {
		t.Errorf("%+v", glb.Asset)
	}
	primitive := glb.Meshes[0].Primitives[0]
	triangles := glb.Accessors[primitive.Indices].Count / 3
	// Two triangles for each voxel face on the outside, less at the edges.
	if faces := 2 * (8*8 + 8*4 + 8*4); triangles != report.Triangles || triangles < faces || triangles > 4*faces {
		t.Errorf("%d triangles for %d faces, %d reported", triangles, faces, report.Triangles)
	}
	bounds := glb.Accessors[primitive.Attributes.POSITION]
	// The centres of the first and the last voxel: columns run along x.
	for axis, want := range [3]struct{ first, last, spacing float64 }{
		{-10 + 10*e2eColMm, -10 + 17*e2eColMm, e2eColMm},
		{-20 + 12*e2eRowMm, -20 + 19*e2eRowMm, e2eRowMm},
		{7 * e2eSliceMm, 10 * e2eSliceMm, e2eSliceMm},
	} {
		low, high := want.first-1000*bounds.Min[axis], 1000*bounds.Max[axis]-want.last
		if low < 0 || low > want.spacing || high < 0 || high > want.spacing {
			t.Errorf("axis %d: %g to %g m, voxels from %g to %g mm", axis, bounds.Min[axis], bounds.Max[axis], want.first, want.last)
		}
	}
	e.want(http.StatusConflict, http.MethodGet, "/v1/dicom/surface?collection=scans&huMin=300&huMax=3071&key="+e2eLossless.key(), "", nil)
	e.want(http.StatusConflict, http.MethodGet, "/v1/dicom/surface?collection=scans&huMin=300&huMax=3071&key="+e2eXray.key(), "", nil)
}

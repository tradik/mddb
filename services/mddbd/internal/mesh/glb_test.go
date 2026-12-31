package mesh

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func testMeta() Meta {
	return Meta{IntervalMin: new(0), IntervalMax: new(2000), SeriesKey: "series/1", StudyDate: "2026-01-02", FrameOfReferenceUID: "1.2.3"}
}

func ballGLB(t *testing.T) (Mesh, Meta, []byte) {
	t.Helper()
	s := &scene{geometry: axial(30, 30, 1, 1), value: ball(Vec3{14, 15, 16}, 10, 1.5)}
	s.geometry.Origin = Vec3{-20, -5, 400}
	m, report := build(t, s, interval(testMin, testMax))
	meta := testMeta()
	meta.Report = &report
	return m, meta, encode(t, m, meta)
}

func encode(t *testing.T, m Mesh, meta Meta) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := WriteGLB(&out, m, meta); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestGLBStructure checks the bytes against the specification without the
// package's own reader.
func TestGLBStructure(t *testing.T) {
	m, _, data := ballGLB(t)
	word := func(at int) int { return int(binary.LittleEndian.Uint32(data[at:])) }
	if string(data[:4]) != "glTF" || word(4) != 2 || word(8) != len(data) {
		t.Fatalf("header % x", data[:12])
	}
	jsonSize := word(12)
	if jsonSize%4 != 0 || string(data[16:20]) != "JSON" {
		t.Fatalf("JSON chunk of %d bytes, type %q", jsonSize, data[16:20])
	}
	binHead := 20 + jsonSize
	if word(binHead)%4 != 0 || string(data[binHead+4:binHead+8]) != "BIN\x00" || binHead+8+word(binHead) != len(data) {
		t.Fatalf("binary chunk of %d bytes, type %q", word(binHead), data[binHead+4:binHead+8])
	}
	body := data[binHead+8:]

	var doc map[string]any
	if err := json.Unmarshal(data[20:binHead], &doc); err != nil {
		t.Fatal(err)
	}
	extras := doc["asset"].(map[string]any)["extras"].(map[string]any)
	for key, want := range map[string]any{
		"seriesKey": "series/1", "studyDate": "2026-01-02", "frameOfReferenceUid": "1.2.3",
		"intervalMin": 0.0, "intervalMax": 2000.0, "alignment": "not aligned with other studies",
	} {
		if extras[key] != want {
			t.Errorf("extras[%q] = %v, want %v", key, extras[key], want)
		}
	}
	if doc["asset"].(map[string]any)["version"] != "2.0" || !strings.HasPrefix(extras["units"].(string), "metres") {
		t.Errorf("asset = %v", doc["asset"])
	}

	accessors, views := doc["accessors"].([]any), doc["bufferViews"].([]any)
	end := 0.0
	for i, want := range []struct {
		component, target float64
		kind              string
		count, bytes      int
	}{
		{5126, 34962, "VEC3", len(m.Positions) / 3, 4 * len(m.Positions)},
		{5126, 34962, "VEC3", len(m.Positions) / 3, 4 * len(m.Positions)},
		{5125, 34963, "SCALAR", len(m.Indices), 4 * len(m.Indices)},
	} {
		accessor, view := accessors[i].(map[string]any), views[i].(map[string]any)
		if accessor["componentType"] != want.component || accessor["type"] != want.kind ||
			accessor["count"] != float64(want.count) || accessor["bufferView"] != float64(i) {
			t.Errorf("accessor %d = %v", i, accessor)
		}
		if view["target"] != want.target || view["byteLength"] != float64(want.bytes) || view["byteOffset"] != end {
			t.Errorf("view %d = %v", i, view)
		}
		end += float64(want.bytes)
	}
	if buffer := doc["buffers"].([]any)[0].(map[string]any); buffer["byteLength"] != end || int(end) != len(body) {
		t.Errorf("buffer %v, views end at %g, chunk has %d", buffer, end, len(body))
	}

	low := []any{math.Inf(1), math.Inf(1), math.Inf(1)}
	high := []any{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range m.Positions {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(body[4*i:])))
		low[i%3], high[i%3] = min(low[i%3].(float64), v), max(high[i%3].(float64), v)
	}
	if position := accessors[0].(map[string]any); !reflect.DeepEqual(position["min"], low) || !reflect.DeepEqual(position["max"], high) {
		t.Errorf("bounds %v %v, stored %v %v", position["min"], position["max"], low, high)
	}
	if z := low[2].(float64); math.Abs(z-0.406) > 0.0002 {
		t.Errorf("lowest z = %g, want 0.406 m", z)
	}
}

func TestGLBRoundTrip(t *testing.T) {
	m, meta, data := ballGLB(t)
	got, gotMeta, err := ReadGLB(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotMeta, meta) || !reflect.DeepEqual(got.Indices, m.Indices) || !reflect.DeepEqual(got.Normals, m.Normals) {
		t.Error("metadata, indices or normals changed")
	}
	for i := range m.Positions {
		if math.Abs(float64(got.Positions[i]-m.Positions[i])) > 1e-4 {
			t.Fatalf("position %d: %g became %g", i, m.Positions[i], got.Positions[i])
		}
	}
	near(t, "low corner", got.BoundsMin, Vec3{float64(m.BoundsMin[0]), float64(m.BoundsMin[1]), float64(m.BoundsMin[2])}, 1e-4)
}

func TestGLBOfEmptyMesh(t *testing.T) {
	data := encode(t, Mesh{}, testMeta())
	got, meta, err := ReadGLB(bytes.NewReader(data))
	if err != nil || len(got.Positions) != 0 || !reflect.DeepEqual(meta, testMeta()) {
		t.Errorf("mesh %v, meta %v, err %v", got, meta, err)
	}
	if bytes.Contains(data, []byte("accessors")) || bytes.Contains(data, []byte("BIN\x00")) {
		t.Error("glTF forbids empty arrays and accessors without elements")
	}
}

func tetrahedron() Mesh {
	m := Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1}, Indices: []uint32{0, 2, 1, 0, 1, 3, 0, 3, 2, 1, 2, 3}}
	m.measure()
	return m
}

func TestWriteGLBRejectsBrokenMeshes(t *testing.T) {
	for name, change := range map[string]func(m *Mesh){
		"partial vertex":   func(m *Mesh) { m.Positions = m.Positions[:11] },
		"missing normals":  func(m *Mesh) { m.Normals = nil },
		"partial triangle": func(m *Mesh) { m.Indices = m.Indices[:4] },
		"no triangles":     func(m *Mesh) { m.Indices = nil },
		"no vertices":      func(m *Mesh) { m.Positions, m.Normals = nil, nil },
		"index too large":  func(m *Mesh) { m.Indices[5] = 4 },
		"too many":         func(m *Mesh) { m.Indices = make([]uint32, 3*MaxMaxTriangles+3) },
	} {
		m := tetrahedron()
		change(&m)
		if err := WriteGLB(io.Discard, m, Meta{}); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := WriteGLB(io.Discard, tetrahedron(), Meta{SeriesKey: strings.Repeat("x", maxJSONSize)}); !errors.Is(err, ErrMalformed) {
		t.Errorf("oversized metadata: err = %v", err)
	}
	if err := WriteGLB(io.Discard, tetrahedron(), Meta{Report: &Report{AreaMm2: math.NaN()}}); err == nil {
		t.Error("JSON cannot hold NaN")
	}
}

type failingStream struct{ err error }

func (f failingStream) Write([]byte) (int, error) { return 0, f.err }
func (f failingStream) Read([]byte) (int, error)  { return 0, f.err }

func TestStreamErrorsAreReturned(t *testing.T) {
	stream := failingStream{errors.New("closed")}
	if err := WriteGLB(stream, tetrahedron(), Meta{}); !errors.Is(err, stream.err) {
		t.Errorf("write: err = %v", err)
	}
	if _, _, err := ReadGLB(stream); !errors.Is(err, stream.err) {
		t.Errorf("read: err = %v", err)
	}
}

// container assembles a GLB file from raw chunks.
func container(header string, body []byte) []byte {
	for len(header)%4 != 0 {
		header += " "
	}
	var out bytes.Buffer
	w := &wordWriter{w: &out}
	w.size(glbMagic)
	w.size(glbVersion)
	w.size(glbHeaderSize + 2*chunkHeadSize + len(header) + len(body))
	w.size(len(header))
	w.size(chunkJSON)
	w.flush()
	w.write([]byte(header))
	w.size(len(body))
	w.size(chunkBinary)
	w.flush()
	w.write(body)
	return out.Bytes()
}

func TestReadGLBRejectsBrokenFiles(t *testing.T) {
	good := encode(t, tetrahedron(), Meta{})
	jsonSize := int(binary.LittleEndian.Uint32(good[12:]))
	header, body := string(good[20:20+jsonSize]), good[28+jsonSize:]
	if _, _, err := ReadGLB(bytes.NewReader(container(header, body))); err != nil {
		t.Fatalf("the unchanged file must be accepted: %v", err)
	}
	patched := func(at int, value byte) []byte {
		data := bytes.Clone(good)
		data[at] = value
		return data
	}
	trailing := append(bytes.Clone(good), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(trailing[8:], uint32(len(trailing))) // #nosec G115 -- small test file
	badIndex := bytes.Clone(body)
	badIndex[len(badIndex)-4] = 9
	for name, data := range map[string][]byte{
		"empty":           nil,
		"magic":           patched(0, 'x'),
		"version":         patched(4, 1),
		"length":          good[:len(good)-4],
		"chunk type":      patched(16, 'X'),
		"chunk length":    patched(12, good[12]+1),
		"trailing data":   trailing,
		"not JSON":        container("{", body),
		"glTF version":    container(strings.Replace(header, `"version":"2.0"`, `"version":"1.0"`, 1), body),
		"no mesh":         container(strings.Replace(header, `{"mesh":0}`, `{}`, 1), body),
		"no accessors":    container(strings.Replace(header, `"accessors"`, `"other"`, 1), body),
		"count":           container(strings.Replace(header, `"count":4`, `"count":5`, 1), body),
		"component type":  container(strings.Replace(header, `5125`, `5123`, 1), body),
		"wrong bounds":    container(strings.Replace(header, `"min":[0,`, `"min":[1,`, 1), body),
		"index too large": container(header, badIndex),
	} {
		if _, _, err := ReadGLB(bytes.NewReader(data)); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// Moving a mesh takes its vertices, its directions and its bounds along.
func TestMove(t *testing.T) {
	m := Mesh{Positions: []float32{1, 2, 3, -4, 5, 6}, Normals: []float32{1, 0, 0, 0, 1, 0}}
	turn := func(v [3]float64) [3]float64 { return [3]float64{-v[1], v[0], v[2]} }
	m.Move(func(v [3]float64) [3]float64 { v = turn(v); v[2] += 10; return v }, turn)
	if !slices.Equal(m.Positions, []float32{-2, 1, 13, -5, -4, 16}) || !slices.Equal(m.Normals, []float32{0, 1, 0, -1, 0, 0}) ||
		m.BoundsMin != [3]float32{-5, -4, 13} || m.BoundsMax != [3]float32{-2, 1, 16} {
		t.Errorf("%+v", m)
	}
}

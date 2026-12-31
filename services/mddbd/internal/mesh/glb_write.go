package mesh

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
)

// Meta describes where a surface comes from. It is stored in asset.extras of
// the GLB file. Do not put identifying data in it.
type Meta struct {
	// IntervalMin and IntervalMax are the enclosed values, both included; nil
	// for the surface of a mask, which MaskKey and MaskLabel name.
	IntervalMin *int   `json:"intervalMin,omitempty"`
	IntervalMax *int   `json:"intervalMax,omitempty"`
	MaskKey     string `json:"maskKey,omitempty"`
	MaskLabel   string `json:"maskLabel,omitempty"`
	// ReferenceMaskKey names the mask of another study the surface was moved
	// onto; its coordinates are then those of that study.
	ReferenceMaskKey    string `json:"referenceMaskKey,omitempty"`
	SeriesKey           string `json:"seriesKey,omitempty"`
	StudyDate           string `json:"studyDate,omitempty"`
	FrameOfReferenceUID string `json:"frameOfReferenceUid,omitempty"`
	// Recognizable is yes, no or unknown: whether a person could be recognized
	// from the source.
	Recognizable string `json:"recognizable,omitempty"`
	// Report travels with the surface so that a viewer can show it.
	Report *Report `json:"report,omitempty"`
}

// maxJSONSize bounds the JSON chunk, which holds only fixed structure and Meta.
const maxJSONSize = 4 << 20

// WriteGLB writes m as a binary glTF 2.0 file in metres. An empty mesh gives a
// valid file whose only node has no mesh.
func WriteGLB(w io.Writer, m Mesh, meta Meta) error {
	if err := m.check(); err != nil {
		return err
	}
	document, binarySize := describe(m, meta)
	header, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("mesh: encode glTF: %w", err)
	}
	for len(header)%4 != 0 {
		header = append(header, ' ')
	}
	if len(header) > maxJSONSize {
		return fmt.Errorf("%w: metadata of %d bytes", ErrMalformed, len(header))
	}
	total := glbHeaderSize + chunkHeadSize + len(header)
	if binarySize > 0 {
		total += chunkHeadSize + binarySize
	}

	out := &wordWriter{w: w, buffer: make([]byte, 0, wordBufferSize)}
	out.size(glbMagic)
	out.size(glbVersion)
	out.size(total)
	out.size(len(header))
	out.size(chunkJSON)
	out.flush()
	out.write(header)
	if binarySize > 0 {
		out.size(binarySize)
		out.size(chunkBinary)
		for _, position := range m.Positions {
			out.word(math.Float32bits(toMetres(position)))
		}
		for _, component := range m.Normals {
			out.word(math.Float32bits(component))
		}
		for _, index := range m.Indices {
			out.word(index)
		}
	}
	out.flush()
	return out.err
}

// check verifies the structure WriteGLB relies on.
func (m *Mesh) check() error {
	vertices := len(m.Positions) / 3
	switch {
	case len(m.Positions)%3 != 0 || len(m.Normals) != len(m.Positions) || len(m.Indices)%3 != 0:
		return fmt.Errorf("%w: %d position, %d normal and %d index values", ErrMalformed, len(m.Positions), len(m.Normals), len(m.Indices))
	case (len(m.Indices) == 0) != (vertices == 0):
		return fmt.Errorf("%w: vertices without triangles or triangles without vertices", ErrMalformed)
	case len(m.Indices)/3 > MaxMaxTriangles || vertices > 3*MaxMaxTriangles:
		return fmt.Errorf("%w: %d triangles, %d vertices", ErrMalformed, len(m.Indices)/3, vertices)
	}
	for _, index := range m.Indices {
		if int(index) >= vertices {
			return fmt.Errorf("%w: index %d of %d vertices", ErrMalformed, index, vertices)
		}
	}
	return nil
}

func toMetres(mm float32) float32 { return float32(float64(mm) * metresPerMm) }

// describe builds the JSON part and returns the size of the binary part. All
// values are four bytes wide, so every view is aligned without padding.
func describe(m Mesh, meta Meta) (gltfDocument, int) {
	alignment := alignmentStatement
	if meta.ReferenceMaskKey != "" {
		alignment = movedStatement
	}
	document := gltfDocument{
		Asset: gltfAsset{
			Version:   gltfVersion,
			Generator: gltfGenerator,
			Extras:    Extras{Meta: meta, Units: unitsStatement, Axes: axesStatement, Alignment: alignment},
		},
		Scenes: []gltfScene{{Nodes: []int{0}}},
		Nodes:  []gltfNode{{}},
	}
	if len(m.Indices) == 0 {
		return document, 0
	}
	vectorBytes, indexBytes := 4*len(m.Positions), 4*len(m.Indices)
	size := 2*vectorBytes + indexBytes
	document.Nodes[0].Mesh = new(int)
	document.Meshes = []gltfMesh{{Primitives: []gltfPrimitive{{
		Attributes: gltfAttributes{Position: viewPositions, Normal: viewNormals},
		Indices:    viewIndices,
		Mode:       modeTriangles,
	}}}}
	vertices := len(m.Positions) / 3
	document.Accessors = []gltfAccessor{
		viewPositions: {
			BufferView: viewPositions, ComponentType: componentFloat32, Count: vertices, Type: "VEC3",
			Min: metres(m.BoundsMin), Max: metres(m.BoundsMax),
		},
		viewNormals: {BufferView: viewNormals, ComponentType: componentFloat32, Count: vertices, Type: "VEC3"},
		viewIndices: {BufferView: viewIndices, ComponentType: componentUint32, Count: len(m.Indices), Type: "SCALAR"},
	}
	document.BufferViews = []gltfBufferView{
		viewPositions: {ByteLength: vectorBytes, Target: targetVertices},
		viewNormals:   {ByteOffset: vectorBytes, ByteLength: vectorBytes, Target: targetVertices},
		viewIndices:   {ByteOffset: 2 * vectorBytes, ByteLength: indexBytes, Target: targetIndices},
	}
	document.Buffers = []gltfBuffer{{ByteLength: size}}
	return document, size
}

// metres converts a corner exactly as WriteGLB converts the vertices, so the
// bounds equal the stored extremes bit for bit.
func metres(corner [3]float32) []float64 {
	return exact([3]float32{toMetres(corner[0]), toMetres(corner[1]), toMetres(corner[2])})
}

// exact widens a corner without rounding.
func exact(corner [3]float32) []float64 {
	return []float64{float64(corner[0]), float64(corner[1]), float64(corner[2])}
}

const wordBufferSize = 32 << 10

// wordWriter writes little-endian 32-bit words through a buffer and keeps the
// first error.
type wordWriter struct {
	w      io.Writer
	buffer []byte
	err    error
}

// size writes a length or a constant. WriteGLB bounds all of them below 1 GiB.
func (o *wordWriter) size(value int) {
	o.word(uint32(value)) // #nosec G115 -- see above
}

func (o *wordWriter) word(value uint32) {
	o.buffer = binary.LittleEndian.AppendUint32(o.buffer, value)
	if len(o.buffer) >= wordBufferSize {
		o.flush()
	}
}

func (o *wordWriter) flush() {
	o.write(o.buffer)
	o.buffer = o.buffer[:0]
}

func (o *wordWriter) write(data []byte) {
	if o.err == nil {
		_, o.err = o.w.Write(data)
	}
}

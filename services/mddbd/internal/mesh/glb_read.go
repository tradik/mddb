package mesh

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
)

// maxGLBSize is the size of the largest file WriteGLB can produce.
const maxGLBSize = maxJSONSize + 64 + MaxMaxTriangles*(3*4+3*2*3*4)

// ReadGLB reads a file written by WriteGLB back into millimetres and checks it
// against the glTF 2.0 rules such a file relies on. It is meant for checking
// our own output; it is not a general glTF reader.
func ReadGLB(r io.Reader) (Mesh, Meta, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxGLBSize+1))
	if err != nil {
		return Mesh{}, Meta{}, fmt.Errorf("mesh: read GLB: %w", err)
	}
	header, body, err := splitChunks(data)
	if err != nil {
		return Mesh{}, Meta{}, err
	}
	var document gltfDocument
	if err := json.Unmarshal(header, &document); err != nil {
		return Mesh{}, Meta{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	meta := document.Asset.Extras.Meta
	if document.Asset.Version != gltfVersion || len(document.Scenes) != 1 || len(document.Nodes) != 1 {
		return Mesh{}, meta, fmt.Errorf("%w: not one node in one glTF 2.0 scene", ErrMalformed)
	}
	if document.Nodes[0].Mesh == nil {
		if len(body) != 0 || len(document.Meshes)+len(document.Accessors)+len(document.Buffers) != 0 {
			return Mesh{}, meta, fmt.Errorf("%w: data without a mesh", ErrMalformed)
		}
		return Mesh{}, meta, nil
	}
	mesh, err := decodeMesh(document, body)
	return mesh, meta, err
}

// splitChunks checks the container and returns the JSON and the binary chunk.
func splitChunks(data []byte) (header, body []byte, err error) {
	word := binary.LittleEndian.Uint32
	if len(data) < glbHeaderSize || word(data) != glbMagic || word(data[4:]) != glbVersion || uint64(word(data[8:])) != uint64(len(data)) {
		return nil, nil, fmt.Errorf("%w: GLB header", ErrMalformed)
	}
	rest := data[glbHeaderSize:]
	var chunks [2][]byte
	for i, kind := range []uint32{chunkJSON, chunkBinary} {
		if i > 0 && len(rest) == 0 {
			break
		}
		if len(rest) < chunkHeadSize || word(rest[4:]) != kind {
			return nil, nil, fmt.Errorf("%w: head of chunk %d", ErrMalformed, i)
		}
		size := uint64(word(rest))
		rest = rest[chunkHeadSize:]
		if size%4 != 0 || size > uint64(len(rest)) {
			return nil, nil, fmt.Errorf("%w: length of chunk %d", ErrMalformed, i)
		}
		chunks[i], rest = rest[:size], rest[size:]
	}
	if len(rest) != 0 {
		return nil, nil, fmt.Errorf("%w: data after the last chunk", ErrMalformed)
	}
	return chunks[0], chunks[1], nil
}

// decodeMesh rebuilds the mesh and compares the description in the file with
// the one WriteGLB gives that mesh. Equality covers component types, targets,
// offsets, lengths, counts and the position bounds in one step.
func decodeMesh(document gltfDocument, body []byte) (Mesh, error) {
	if len(document.Accessors) != viewCount {
		return Mesh{}, fmt.Errorf("%w: %d accessors", ErrMalformed, len(document.Accessors))
	}
	vertices, indices := document.Accessors[viewPositions].Count, document.Accessors[viewIndices].Count
	if vertices < 1 || vertices > len(body)/24 || indices < 1 || 24*vertices+4*indices != len(body) {
		return Mesh{}, fmt.Errorf("%w: %d vertices and %d indices in %d bytes", ErrMalformed, vertices, indices, len(body))
	}
	stored := Mesh{Positions: floats(body[:12*vertices]), Normals: floats(body[12*vertices : 24*vertices])}
	for index := body[24*vertices:]; len(index) > 0; index = index[4:] {
		stored.Indices = append(stored.Indices, binary.LittleEndian.Uint32(index))
	}
	if err := stored.check(); err != nil {
		return Mesh{}, err
	}
	if err := sameLayout(document, stored); err != nil {
		return Mesh{}, err
	}
	for i := range stored.Positions {
		stored.Positions[i] = float32(float64(stored.Positions[i]) * mmPerMetre)
	}
	stored.bound()
	return stored, nil
}

// sameLayout expects stored in metres, as read from the file.
func sameLayout(document gltfDocument, stored Mesh) error {
	stored.bound()
	want, _ := describe(stored, document.Asset.Extras.Meta)
	want.Accessors[viewPositions].Min = exact(stored.BoundsMin)
	want.Accessors[viewPositions].Max = exact(stored.BoundsMax)
	if !reflect.DeepEqual(document, want) {
		return fmt.Errorf("%w: the description does not match the data", ErrMalformed)
	}
	return nil
}

func floats(data []byte) []float32 {
	values := make([]float32, 0, len(data)/4)
	for ; len(data) > 0; data = data[4:] {
		values = append(values, math.Float32frombits(binary.LittleEndian.Uint32(data)))
	}
	return values
}

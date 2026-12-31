package mesh

// Constants of the glTF 2.0 specification and its binary container (GLB).
const (
	glbMagic      = 0x46546C67 // "glTF"
	glbVersion    = 2
	chunkJSON     = 0x4E4F534A // "JSON"
	chunkBinary   = 0x004E4942 // "BIN"
	glbHeaderSize = 12
	chunkHeadSize = 8

	componentUint32  = 5125
	componentFloat32 = 5126
	targetVertices   = 34962 // ARRAY_BUFFER
	targetIndices    = 34963 // ELEMENT_ARRAY_BUFFER
	modeTriangles    = 4
)

// Buffer views and accessors, in file order.
const (
	viewPositions = iota
	viewNormals
	viewIndices
	viewCount
)

const (
	gltfVersion   = "2.0"
	gltfGenerator = "mddb mesh"
	// Statements every file carries, because the numbers alone invite wrong use.
	unitsStatement     = "metres; 1 unit is 1000 mm"
	axesStatement      = "patient frame of the scanner, right-handed: +x left, +y back, +z head"
	alignmentStatement = "not aligned with other studies"
	movedStatement     = "moved as a whole onto the organ of referenceMaskKey"
)

const (
	metresPerMm = 0.001
	mmPerMetre  = 1000
)

type gltfDocument struct {
	Asset       gltfAsset        `json:"asset"`
	Scene       int              `json:"scene"`
	Scenes      []gltfScene      `json:"scenes"`
	Nodes       []gltfNode       `json:"nodes"`
	Meshes      []gltfMesh       `json:"meshes,omitempty"`
	Accessors   []gltfAccessor   `json:"accessors,omitempty"`
	BufferViews []gltfBufferView `json:"bufferViews,omitempty"`
	Buffers     []gltfBuffer     `json:"buffers,omitempty"`
}

type gltfAsset struct {
	Version   string `json:"version"`
	Generator string `json:"generator"`
	Extras    Extras `json:"extras"`
}

// Extras is asset.extras of a file: where the surface comes from, and how its
// coordinates are to be read.
type Extras struct {
	Meta
	Units     string `json:"units"`
	Axes      string `json:"axes"`
	Alignment string `json:"alignment"`
}

type gltfScene struct {
	Nodes []int `json:"nodes"`
}

// gltfNode has no mesh when the surface is empty.
type gltfNode struct {
	Mesh *int `json:"mesh,omitempty"`
}

type gltfMesh struct {
	Primitives []gltfPrimitive `json:"primitives"`
}

type gltfPrimitive struct {
	Attributes gltfAttributes `json:"attributes"`
	Indices    int            `json:"indices"`
	Mode       int            `json:"mode"`
}

type gltfAttributes struct {
	Position int `json:"POSITION"`
	Normal   int `json:"NORMAL"`
}

type gltfAccessor struct {
	BufferView    int       `json:"bufferView"`
	ComponentType int       `json:"componentType"`
	Count         int       `json:"count"`
	Type          string    `json:"type"`
	Min           []float64 `json:"min,omitempty"`
	Max           []float64 `json:"max,omitempty"`
}

type gltfBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	Target     int `json:"target"`
}

type gltfBuffer struct {
	ByteLength int `json:"byteLength"`
}

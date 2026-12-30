// Package mesh turns a stack of scalar slices into a triangle surface around
// the voxels whose value lies in a chosen interval, and writes it as a binary
// glTF 2.0 file.
//
// Coordinates are millimetres in the patient frame of the source: DICOM's
// right-handed x to the left, y to the back, z to the head. Triangles are
// counter-clockwise seen from outside the enclosed region.
//
// The surface is always closed. Where the region reaches the end of the data,
// or a missing slice, it is cut flat half a voxel beyond the last sample and
// the Report says so.
//
// Memory: one source slice (2 bytes per pixel), two working layers of at most
// (MaxInPlane+2)² samples at 13 bytes each with 4 more for the edges between
// them, and the mesh, at most 30 bytes per allowed triangle, about twice that
// while its slices grow. With the defaults and 512×512 slices that is below
// 25 MB, whatever the number of slices.
package mesh

import (
	"context"
	"errors"
)

// Errors a caller can tell apart with errors.Is.
var (
	// ErrGeometry marks a volume whose geometry cannot be meshed.
	ErrGeometry = errors.New("mesh: invalid geometry")
	// ErrOptions marks options outside their documented range.
	ErrOptions = errors.New("mesh: invalid options")
	// ErrTooManyTriangles means the surface exceeds MaxTriangles even at the
	// coarsest sampling.
	ErrTooManyTriangles = errors.New("mesh: surface exceeds the triangle limit")
	// ErrMalformed marks a mesh or a GLB file that breaks its own structure.
	ErrMalformed = errors.New("mesh: malformed")
)

// Vec3 is a point or a direction in the patient frame.
type Vec3 [3]float64

// Geometry places the samples of a volume in the patient frame. The centre of
// the sample (slice k, row r, column c) is
//
//	Origin + c·ColSpacing·RowDirection + r·RowSpacing·ColDirection
//	       + (Positions[k]−Positions[0])·Normal
type Geometry struct {
	Rows, Cols int
	// RowSpacing is the distance between rows and ColSpacing the distance
	// between columns, in mm: the first and second value of DICOM PixelSpacing.
	RowSpacing, ColSpacing float64
	// Positions holds one entry per slice: its place along Normal in mm,
	// strictly ascending or strictly descending, at least two entries.
	Positions []float64
	// Origin is the centre of the first sample of slice 0.
	Origin Vec3
	// RowDirection points along a row (growing column index) and ColDirection
	// along a column (growing row index): the first and second triplet of DICOM
	// ImageOrientationPatient. Normal is the slice normal. Unit vectors.
	RowDirection, ColDirection, Normal Vec3
}

// SliceReader delivers the values of a volume.
type SliceReader interface {
	// ReadSlice fills dst, Rows×Cols values in row-major order, with the slice
	// at index. Build asks for ascending indices and starts again from the
	// first one when it has to repeat a pass. dst is reused between calls.
	ReadSlice(ctx context.Context, index int, dst []int16) error
}

// Volume is the input of Build.
type Volume struct {
	Geometry Geometry
	Slices   SliceReader
}

// Range selects the indices Start ≤ i < End. The zero Range selects all.
type Range struct {
	Start, End int
}

// Box restricts the surface to a part of the volume. The zero Box is all of it.
type Box struct {
	Slices, Rows, Cols Range
}

// Defaults and limits of Options.
const (
	DefaultMaxInPlane   = 256
	DefaultMaxTriangles = 300_000
	DefaultGapTolerance = 1.5

	MinMaxInPlane   = 8
	MaxMaxInPlane   = 1024
	MinMaxTriangles = 1_000
	MaxMaxTriangles = 5_000_000
)

// Options selects the surface and bounds its size. A zero limit means its
// default.
type Options struct {
	// Min and Max enclose the voxels with Min ≤ value ≤ Max.
	Min, Max int
	Box      Box
	// MaxInPlane is the largest number of samples along a row or a column.
	// Larger slices are averaged in blocks.
	MaxInPlane int
	// MaxTriangles bounds the surface. A larger one is built again from
	// coarser samples; it is never cut short.
	MaxTriangles int
	// GapTolerance times the median slice distance is the largest distance the
	// surface bridges. At least 1.
	GapTolerance float64
}

// Mesh is an indexed triangle surface. Positions and Normals hold x, y, z per
// vertex, Indices three vertices per triangle.
type Mesh struct {
	Positions []float32
	// Normals are unit vectors: the area-weighted mean of the adjacent faces.
	// They follow both walls of an interval, where the value gradient would
	// point inwards on one of them, and need no further slices in memory.
	Normals []float32
	Indices []uint32
	// BoundsMin and BoundsMax are the corners of the bounding box, zero for an
	// empty mesh.
	BoundsMin, BoundsMax [3]float32
}

// Gap is a distance between neighbouring slices that the surface does not
// bridge.
type Gap struct {
	// AfterSlice is the index of the last slice before the gap.
	AfterSlice int     `json:"afterSlice"`
	DistanceMm float64 `json:"distanceMm"`
	// Cut is true when the enclosed region reaches the gap.
	Cut bool `json:"cut"`
}

// Report says how a surface was built and what it measures.
type Report struct {
	Triangles int `json:"triangles"`
	Vertices  int `json:"vertices"`
	// SlicesUsed is the number of source slices read for the surface.
	SlicesUsed int `json:"slicesUsed"`
	// InPlaneFactor and SliceFactor are the block sizes averaged into one
	// sample; 1 is full resolution.
	InPlaneFactor int `json:"inPlaneFactor"`
	SliceFactor   int `json:"sliceFactor"`
	// TriangleLimitActed is true when MaxTriangles forced coarser samples.
	TriangleLimitActed bool `json:"triangleLimitActed"`
	// MeshVolumeMm3 is the volume enclosed by the triangles.
	MeshVolumeMm3 float64 `json:"meshVolumeMm3"`
	// Voxels and VoxelVolumeMm3 count the source voxels in the interval, always
	// at full resolution.
	Voxels         int64   `json:"voxels"`
	VoxelVolumeMm3 float64 `json:"voxelVolumeMm3"`
	AreaMm2        float64 `json:"areaMm2"`
	// Open is true when the region reaches the edge of the volume, of the box
	// or of a gap. The surface is cut flat there and the volumes are lower
	// bounds.
	Open bool  `json:"open"`
	Gaps []Gap `json:"gaps,omitempty"`
}

// Build extracts the surface of the voxels in the interval of opts. No voxel in
// the interval gives an empty mesh and no error.
func Build(ctx context.Context, volume Volume, opts Options) (Mesh, Report, error) {
	opts, err := prepare(volume, opts)
	if err != nil {
		return Mesh{}, Report{}, err
	}
	g := &volume.Geometry
	res := firstResolution(opts)
	raw := make([]int16, g.Rows*g.Cols)
	for {
		pass := newExtraction(volume, opts, res, raw)
		if err := pass.run(ctx); err != nil {
			return Mesh{}, Report{}, err
		}
		if !pass.overLimit() {
			mesh, report := pass.finish()
			report.TriangleLimitActed = res != firstResolution(opts)
			return mesh, report, nil
		}
		coarser, ok := res.coarsen(g, opts, pass.triangles)
		if !ok {
			return Mesh{}, Report{}, ErrTooManyTriangles
		}
		res = coarser
	}
}

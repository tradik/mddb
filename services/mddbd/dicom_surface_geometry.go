package main

import (
	"math"
	"slices"

	"mddb/internal/mesh"
	"mddb/internal/volume"
)

// Where the voxels of a surface lie in the patient, and which series have no
// such place.

// dicomBridgedSteps times the usual slice distance is the largest distance
// a surface bridges. From 1.5 on the manifest reports a missing slice.
const dicomBridgedSteps = 1.49

// surfaceGeometry places the series for package mesh and returns the gap
// tolerance that keeps a missing slice open. It refuses a series that has no
// known place in the patient, and a tilted stack, which package mesh would
// draw straightened.
func (d *dicomSeries) surfaceGeometry() (mesh.Geometry, float64, error) {
	refuse := func(reason string) (mesh.Geometry, float64, error) { return mesh.Geometry{}, 0, dicomNoSurface(reason) }
	m := d.manifest
	switch {
	case !d.calibrated:
		return refuse("its values are not calibrated")
	case m.Geometry == nil || m.PixelSpacing == nil || !m.PixelSpacing.Anatomical:
		return refuse("the place of its pixels in the patient is not known")
	case m.SliceSpacing <= 0:
		return refuse("it has fewer than two slices in different places")
	}
	g := mesh.Geometry{
		Rows: m.Rows, Cols: m.Cols, RowSpacing: m.PixelSpacing.Row, ColSpacing: m.PixelSpacing.Col,
		Origin:       mesh.Vec3(m.Geometry.Origin),
		RowDirection: mesh.Vec3(m.Geometry.RowDirection), ColDirection: mesh.Vec3(m.Geometry.ColDirection),
		Normal: mesh.Vec3(m.Geometry.SliceNormal),
	}
	var distances []float64
	for i, slice := range m.Slices {
		g.Positions = append(g.Positions, slice.Position)
		if i > 0 {
			distances = append(distances, slice.Position-m.Slices[i-1].Position)
		}
		// Less than half a pixel is lost in the sampling anyway.
		if dicomSideShift(m.Geometry, slice) > min(g.RowSpacing, g.ColSpacing)/2 {
			return refuse("its slices are shifted against each other, as by a tilted scanner")
		}
	}
	// Package mesh measures a gap in units of its own median distance.
	slices.Sort(distances)
	tolerance := dicomBridgedSteps * m.SliceSpacing / distances[len(distances)/2]
	if tolerance < 1 {
		return refuse("too many of its slices are missing")
	}
	return g, tolerance, nil
}

// dicomSideShift is how far, in mm, a slice lies beside the line through the
// first one along the slice normal.
func dicomSideShift(g *volume.Geometry, slice volume.Slice) float64 {
	along := 0.0
	for i, normal := range g.SliceNormal {
		along += (slice.ImagePosition[i] - g.Origin[i]) * normal
	}
	squares := 0.0
	for i, normal := range g.SliceNormal {
		beside := slice.ImagePosition[i] - g.Origin[i] - along*normal
		squares += beside * beside
	}
	return math.Sqrt(squares)
}

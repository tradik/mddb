package dicom

import (
	"cmp"
	"math"
	"slices"
)

// Series is a set of instances in order, with what their geometry looks like.
type Series struct {
	Instances []*Instance
	Geometry  Geometry
}

// Geometry reports how the slices of a series lie in space. All of it is
// measured from the files; nothing is corrected or filled in. Distances are in
// millimetres along the slice normal, indexes refer to Series.Instances.
type Geometry struct {
	SliceCount int
	// OrderedByPosition is false when the slices could not be compared in space
	// and were ordered by Instance Number. The measured fields from Spacing to
	// GantryTilt are zero then.
	OrderedByPosition bool

	// Spacing is the usual distance between neighbouring slices: the median,
	// with duplicate positions left out.
	Spacing float64
	// Coverage is the extent from the first to the last slice center plus one
	// Spacing, for the half slice at each end.
	Coverage float64
	// IrregularSpacing: some distance is neither Spacing nor a multiple of it.
	IrregularSpacing bool
	// Gaps lists the places where whole slices are missing.
	Gaps []Gap
	// Duplicates lists slices at the same position as the one before them.
	Duplicates []int
	// UnevenShift: the slice origins do not lie on a straight line.
	UnevenShift bool
	// GantryTilt is the angle in degrees between the slice normal and the line
	// through the slice origins; zero when they agree within 0.1 degree.
	GantryTilt float64

	// MissingPlanes counts instances without a usable position or orientation.
	MissingPlanes          int
	MixedOrientation       bool
	MixedFramesOfReference bool
	MixedDimensions        bool
	MixedPixelSpacing      bool
	// MultiFrame: some instance has more than one frame. Its frames are not
	// placed in space.
	MultiFrame bool
}

// Gap is a place in a series where slices are missing.
type Gap struct {
	// After is the index of the slice before the gap.
	After int
	// Distance is the distance to the next slice, Missing how many slices of
	// the usual spacing would fit in between.
	Distance float64
	Missing  int
}

// Problems lists in words what keeps the series from being a regular volume.
// Gantry tilt does not: every slice is still where Volume.SliceStep says.
func (g Geometry) Problems() []string {
	checks := []struct {
		found bool
		text  string
	}{
		{g.SliceCount < 2, "fewer than two slices"},
		{g.MissingPlanes > 0, "slices without position or orientation"},
		{g.MixedOrientation, "mixed orientation"},
		{g.MixedFramesOfReference, "mixed frames of reference"},
		{g.MixedDimensions, "mixed rows or columns"},
		{g.MixedPixelSpacing, "mixed pixel spacing"},
		{g.MultiFrame, "multi-frame instances"},
		{len(g.Duplicates) > 0, "duplicate slice positions"},
		{len(g.Gaps) > 0, "missing slices"},
		{g.IrregularSpacing, "irregular slice spacing"},
		{g.UnevenShift, "slices shifted unevenly"},
	}
	var problems []string
	for _, c := range checks {
		if c.found {
			problems = append(problems, c.text)
		}
	}
	return problems
}

const (
	// orientationTolerance bounds the difference between direction cosines
	// that count as equal, about 0.06 degrees.
	orientationTolerance = 1e-3
	// samePosition is the distance below which two slices coincide.
	samePosition = 0.01
	// spacingTolerance is the share of the spacing that rounding of positions
	// may account for; never less than samePosition.
	spacingTolerance = 0.02
	// shiftTolerance is how far off the line a slice origin may lie.
	shiftTolerance = 0.1
	// minTilt is the smallest angle reported as a tilt, in degrees.
	minTilt = 0.1
)

// OrderSeries sorts the instances of one series by position along the slice
// normal and reports the geometry. When the slices do not share an orientation
// and a frame of reference their positions are not comparable, and they are
// sorted by Instance Number instead. The input is not changed; metadata is enough.
func OrderSeries(instances []*Instance) Series {
	s := Series{Instances: slices.Clone(instances), Geometry: Geometry{SliceCount: len(instances)}}
	if len(instances) == 0 {
		return s
	}
	g := &s.Geometry
	planes := make(map[*Instance]plane, len(instances))
	reference := &instances[0].Tech
	for _, in := range instances {
		g.compare(reference, &in.Tech)
		p, ok := planeOf(&in.Tech)
		if !ok {
			g.MissingPlanes++
		}
		planes[in] = p
	}
	if g.MissingPlanes > 0 || g.MixedOrientation || g.MixedFramesOfReference {
		slices.SortStableFunc(s.Instances, byInstanceNumber)
		return s
	}
	normal := planes[instances[0]].normal
	along := func(in *Instance) float64 { return planes[in].origin.dot(normal) }
	slices.SortStableFunc(s.Instances, func(a, b *Instance) int {
		return cmp.Or(cmp.Compare(along(a), along(b)), byInstanceNumber(a, b))
	})
	origins := make([]vec3, len(s.Instances))
	for i, in := range s.Instances {
		origins[i] = planes[in].origin
	}
	g.measure(origins, normal)
	return s
}

// byInstanceNumber puts instances without a number last.
func byInstanceNumber(a, b *Instance) int {
	number := func(in *Instance) int {
		if in.Tech.InstanceNumber == nil {
			return math.MaxInt
		}
		return *in.Tech.InstanceNumber
	}
	return cmp.Compare(number(a), number(b))
}

// compare notes in what an instance differs from the reference one.
func (g *Geometry) compare(reference, t *Technical) {
	a, b := reference.ImageOrientationPatient, t.ImageOrientationPatient
	if a != nil && b != nil && !near(a[:], b[:], orientationTolerance) {
		g.MixedOrientation = true
	}
	if reference.FrameOfReferenceUID != t.FrameOfReferenceUID {
		g.MixedFramesOfReference = true
	}
	if !equalValues(reference.Rows, t.Rows) || !equalValues(reference.Columns, t.Columns) {
		g.MixedDimensions = true
	}
	if !equalValues(reference.PixelSpacing, t.PixelSpacing) {
		g.MixedPixelSpacing = true
	}
	if t.NumberOfFrames != nil && *t.NumberOfFrames > 1 {
		g.MultiFrame = true
	}
}

func equalValues[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// measure fills in what follows from the sorted slice origins.
func (g *Geometry) measure(origins []vec3, normal vec3) {
	g.OrderedByPosition = true
	var steps []float64
	distances := make([]float64, len(origins)-1)
	for i := range distances {
		distances[i] = origins[i+1].sub(origins[i]).dot(normal)
		if distances[i] <= samePosition {
			g.Duplicates = append(g.Duplicates, i+1)
			continue
		}
		steps = append(steps, distances[i])
	}
	if len(steps) == 0 {
		return
	}
	slices.Sort(steps)
	g.Spacing = steps[(len(steps)-1)/2]
	for i, d := range distances {
		if d > samePosition {
			g.classify(i, d)
		}
	}
	g.measureLine(origins, normal)
}

// classify decides whether one distance is regular, a gap or neither.
func (g *Geometry) classify(after int, distance float64) {
	multiple := max(1, math.Round(distance/g.Spacing))
	tolerance := max(samePosition, spacingTolerance*g.Spacing)
	switch {
	case math.Abs(distance-multiple*g.Spacing) > tolerance:
		g.IrregularSpacing = true
	case multiple > 1:
		g.Gaps = append(g.Gaps, Gap{After: after, Distance: distance, Missing: int(multiple) - 1})
	}
}

// measureLine compares the slice origins with the line from the first to the
// last. They leave the normal when the gantry is tilted.
func (g *Geometry) measureLine(origins []vec3, normal vec3) {
	first := origins[0]
	line := origins[len(origins)-1].sub(first)
	extent := line.dot(normal)
	g.Coverage = extent + g.Spacing
	if tilt := math.Atan2(line.cross(normal).length(), extent) * 180 / math.Pi; tilt >= minTilt {
		g.GantryTilt = tilt
	}
	perUnit := line.scale(1 / extent)
	for _, o := range origins {
		offset := o.sub(first)
		if offset.sub(perUnit.scale(offset.dot(normal))).length() > shiftTolerance {
			g.UnevenShift = true
		}
	}
}

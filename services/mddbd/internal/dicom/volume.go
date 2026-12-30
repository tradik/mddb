package dicom

import (
	"fmt"
	"math"
	"strings"
)

// Volume places the slices of a regular CT series in space. It holds no pixels.
//
// The center of the voxel at row r, column c of slice s is, in the patient
// coordinate system in millimetres (PS3.3 section C.7.6.2.1.1):
//
//	Origin + s*SliceStep + r*PixelSpacing[0]*ColumnDirection + c*PixelSpacing[1]*RowDirection
type Volume struct {
	Rows, Columns, Slices int
	// PixelSpacing is the distance between rows, then between columns.
	PixelSpacing [2]float64
	// SliceSpacing is the distance between slices along Normal, measured from
	// their positions and not taken from Slice Thickness.
	SliceSpacing float64
	Origin       [3]float64
	// RowDirection points along a row, ColumnDirection down a column, Normal
	// from slice to slice.
	RowDirection, ColumnDirection, Normal [3]float64
	// SliceStep leads from the origin of a slice to that of the next. It
	// differs from SliceSpacing*Normal when the gantry was tilted.
	SliceStep           [3]float64
	FrameOfReferenceUID string

	instances []*Instance
}

// NewVolume builds a volume from an ordered CT series. A series that is not
// regular gives ErrNotVolume with the list of Geometry.Problems, one that is not
// calibrated gives ErrNotHounsfield. Metadata is enough.
func NewVolume(s Series) (*Volume, error) {
	if problems := s.Geometry.Problems(); len(problems) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrNotVolume, strings.Join(problems, ", "))
	}
	for _, in := range s.Instances {
		if !in.Tech.IsHounsfield() {
			return nil, ErrNotHounsfield
		}
	}
	first, last := &s.Instances[0].Tech, &s.Instances[len(s.Instances)-1].Tech
	spacing, basis := first.MeasurementSpacing()
	if basis != SpacingPatient || first.Rows == nil || first.Columns == nil {
		return nil, fmt.Errorf("%w: pixel spacing or image size is missing", ErrNotVolume)
	}
	p, ok := planeOf(first)
	end, okEnd := planeOf(last)
	if !ok || !okEnd {
		return nil, fmt.Errorf("%w: the series was not ordered by OrderSeries", ErrNotVolume)
	}
	return &Volume{
		Rows: *first.Rows, Columns: *first.Columns, Slices: len(s.Instances),
		PixelSpacing: spacing, SliceSpacing: s.Geometry.Spacing,
		Origin: p.origin, RowDirection: p.row, ColumnDirection: p.column, Normal: p.normal,
		SliceStep:           end.origin.sub(p.origin).scale(1 / float64(len(s.Instances)-1)),
		FrameOfReferenceUID: first.FrameOfReferenceUID,
		instances:           s.Instances,
	}, nil
}

// VoxelSize is the volume of one voxel in cubic millimetres.
func (v *Volume) VoxelSize() Measure {
	return Measure{Size: v.PixelSpacing[0] * v.PixelSpacing[1] * v.SliceSpacing, Unit: UnitCubicMillimetre}
}

// SliceLoader returns the instance at index of the ordered series with its
// pixels. header is the instance the volume was built from.
type SliceLoader func(index int, header *Instance) (*Instance, error)

// VolumeSlice is one slice handed out by EachSlice.
type VolumeSlice struct {
	Index int
	// Instance is the loaded instance, for further use such as Render.
	Instance *Instance
	// HU holds the slice row by row from the top left, rounded and limited to
	// the range of int16. It is reused for the next slice.
	HU []int16
}

// EachSlice loads the slices one after another in physical order and hands them
// to visit, keeping only one at a time. A nil load uses the pixels the instances
// of the series already have. An error from load or visit stops it.
func (v *Volume) EachSlice(load SliceLoader, visit func(VolumeSlice) error) error {
	hu := make([]int16, 0)
	return v.eachInstance(load, func(index int, in *Instance) error {
		var err error
		hu, err = mapFrame(&in.pixels, 0, hu[:0], table(in.pixels.layout, func(stored int) int16 {
			return clampInt16(in.Tech.rescaled(stored))
		}))
		if err != nil {
			return err
		}
		return visit(VolumeSlice{Index: index, Instance: in, HU: hu})
	})
}

func clampInt16(f float64) int16 {
	return int16(math.Round(min(max(f, math.MinInt16), math.MaxInt16)))
}

// Summarize computes a Summary over all voxels, loading slices as EachSlice does.
func (v *Volume) Summarize(load SliceLoader, opts SummaryOptions) (Summary, error) {
	s, err := NewSummarizer(opts, v.VoxelSize())
	if err != nil {
		return Summary{}, err
	}
	err = v.eachInstance(load, func(_ int, in *Instance) error { return s.Add(in, 0) })
	return s.Summary(), err
}

func (v *Volume) eachInstance(load SliceLoader, visit func(int, *Instance) error) error {
	for i, header := range v.instances {
		in := header
		if load != nil {
			var err error
			if in, err = load(i, header); err != nil {
				return err
			}
		}
		if err := v.check(in, header); err != nil {
			return err
		}
		if err := visit(i, in); err != nil {
			return err
		}
	}
	return nil
}

// check refuses a loaded file that is not the slice the geometry was made from.
func (v *Volume) check(in, header *Instance) error {
	if err := in.PixelError(); err != nil {
		return err
	}
	l := in.pixels.layout
	if in.Tech.SOPInstanceUID != header.Tech.SOPInstanceUID || l.rows != v.Rows || l.columns != v.Columns {
		return fmt.Errorf("%w: a loaded slice is not the one in the series", ErrNotVolume)
	}
	if !in.Tech.IsHounsfield() {
		return ErrNotHounsfield
	}
	return nil
}

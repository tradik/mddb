package dicom

import (
	"errors"
	"math"
	"slices"
	"testing"
)

const (
	phantomRows, phantomColumns, phantomSlices = 20, 16, 5
	phantomRadius                              = 6
)

// cylinder is a phantom of 100 HU in air (-1000 HU) with its axis along z, voxels
// of 0.5 x 0.25 x 2 mm. It returns the headers, the loaded slices by UID and how
// many voxels are inside.
func cylinder(t testing.TB) (headers []*Instance, loaded map[string]*Instance, inside int64) {
	t.Helper()
	values := make([]int, 0, phantomRows*phantomColumns)
	for y := range phantomRows {
		for x := range phantomColumns {
			dy, dx := y-phantomRows/2, x-phantomColumns/2
			if dy*dy+dx*dx <= phantomRadius*phantomRadius {
				values = append(values, 1100)
				inside += phantomSlices
				continue
			}
			values = append(values, 0)
		}
	}
	p := picture{rows: phantomRows, columns: phantomColumns, allocated: 16, stored: 12, photometric: "MONOCHROME2"}
	loaded = make(map[string]*Instance)
	for i := range phantomSlices {
		d := p.fields(ctSlice(explicitLE), words(explicitLE, values...)).
			with(0x00080018, "UI", "2.25.6"+string(rune('0'+i))).
			with(0x00200032, "DS", ds(-10, -20, float64(2*i))).
			with(0x00281053, "DS", "1")
		file := d.file(uidExplicit)
		headers = append(headers, mustParse(t, file, Options{Pixels: StopBeforePixels}))
		full := mustParse(t, file, loadPixels)
		loaded[full.Tech.SOPInstanceUID] = full
	}
	return headers, loaded, inside
}

func TestVolume(t *testing.T) {
	headers, loaded, inside := cylinder(t)
	slices.Reverse(headers)
	v, err := NewVolume(OrderSeries(headers))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "size", [3]int{v.Slices, v.Rows, v.Columns}, [3]int{phantomSlices, phantomRows, phantomColumns})
	check(t, "origin", v.Origin, [3]float64{-10, -20, 0})
	check(t, "row direction", v.RowDirection, [3]float64{1, 0, 0})
	check(t, "column direction", v.ColumnDirection, [3]float64{0, 1, 0})
	check(t, "normal", v.Normal, [3]float64{0, 0, 1})
	check(t, "step", v.SliceStep, [3]float64{0, 0, 2})
	check(t, "pixel spacing", v.PixelSpacing, [2]float64{0.5, 0.25})
	check(t, "slice spacing", v.SliceSpacing, 2)
	check(t, "frame of reference", v.FrameOfReferenceUID, "2.25.3")

	load := func(_ int, h *Instance) (*Instance, error) { return loaded[h.Tech.SOPInstanceUID], nil }
	next := 0
	err = v.EachSlice(load, func(s VolumeSlice) error {
		check(t, "index", s.Index, next)
		check(t, "height", s.Instance.Tech.ImagePositionPatient[2], float64(2*next))
		check(t, "voxels", len(s.HU), phantomRows*phantomColumns)
		check(t, "corner", s.HU[0], -1000)
		check(t, "center", s.HU[phantomRows/2*phantomColumns+phantomColumns/2], 100)
		next++
		return nil
	})
	check(t, "error", err, nil)
	check(t, "slices seen", next, phantomSlices)

	total := int64(phantomSlices * phantomRows * phantomColumns)
	sum, err := v.Summarize(load, SummaryOptions{
		Bins: 4, HistogramRange: Interval{-1000, 1000}, Intervals: []Interval{{0, 200}, {-2000, -999}, {100, 100}},
	})
	check(t, "error", err, nil)
	check(t, "unit", sum.ValueUnit, "HU")
	check(t, "count", sum.Count, total)
	checkSlice(t, "intervals", sum.InIntervals, inside, total-inside, inside)
	checkSlice(t, "histogram", sum.Histogram, total-inside, 0, inside, 0)
	approx(t, "volume of the cylinder", sum.Element.Of(inside), float64(inside)*0.25)
	check(t, "volume unit", sum.Element.Unit, "mm³")
	share := float64(inside) / float64(total)
	approx(t, "mean", sum.Mean, -1000+1100*share)
	approx(t, "deviation", sum.StdDev, 1100*math.Sqrt(share*(1-share)))
}

func TestVolumeUsesPixelsAtHand(t *testing.T) {
	v, err := NewVolume(OrderSeries(stack(t, 0, 1)))
	check(t, "error", err, nil)
	stop := errors.New("stop")
	calls := 0
	err = v.EachSlice(nil, func(s VolumeSlice) error {
		calls++
		check(t, "first voxel", s.HU[0], -1004)
		return stop
	})
	check(t, "visit error", err, stop)
	check(t, "calls", calls, 1)
}

func TestNotAVolume(t *testing.T) {
	_, err := NewVolume(OrderSeries(stack(t, 0, 1, 3, 4)))
	check(t, "gap", errors.Is(err, ErrNotVolume), true)
	check(t, "message", err.Error(), "series is not a regular volume: missing slices")

	list := stack(t, 0, 1)
	list[1].Tech.RescaleSlope = nil
	_, err = NewVolume(OrderSeries(list))
	check(t, "not calibrated", err, ErrNotHounsfield)

	list = stack(t, 0, 1)
	list[0].Tech.PixelSpacing, list[1].Tech.PixelSpacing = nil, nil
	_, err = NewVolume(OrderSeries(list))
	check(t, "no spacing", errors.Is(err, ErrNotVolume), true)

	list = stack(t, 0, 1)
	list[1].Tech.ImagePositionPatient = nil
	_, err = NewVolume(Series{Instances: list, Geometry: Geometry{SliceCount: 2}})
	check(t, "made by hand", errors.Is(err, ErrNotVolume), true)
}

func TestLoadedSliceIsChecked(t *testing.T) {
	headers := stack(t, 0, 1)
	v, err := NewVolume(OrderSeries(headers))
	check(t, "error", err, nil)
	gone := errors.New("file gone")
	other := stack(t, 0, 1)[0]
	other.Tech.SOPInstanceUID = "2.25.77"
	uncalibrated := stack(t, 0, 1)[0]
	uncalibrated.Tech.RescaleType = "US"
	empty := &Instance{pixels: pixelStore{err: ErrNoPixelData}}
	for _, c := range []struct {
		in        *Instance
		err, want error
	}{{nil, gone, gone}, {other, nil, ErrNotVolume}, {uncalibrated, nil, ErrNotHounsfield}, {empty, nil, ErrNoPixelData}} {
		_, err := v.Summarize(func(int, *Instance) (*Instance, error) { return c.in, c.err }, SummaryOptions{})
		check(t, c.want.Error(), errors.Is(err, c.want), true)
	}
	_, err = v.Summarize(nil, SummaryOptions{Bins: -1})
	check(t, "options", errors.Is(err, ErrInvalidOption), true)

	broken := picture{rows: 4, columns: 3, allocated: 16, stored: 16, signed: true, photometric: "MONOCHROME2"}.
		fields(ctSlice(explicitLE).with(0x00080018, "UI", headers[0].Tech.SOPInstanceUID), fragments{{}, {1, 2}})
	load := func(int, *Instance) (*Instance, error) { return mustParse(t, broken.file(uidRLE), loadPixels), nil }
	err = v.EachSlice(load, func(VolumeSlice) error { return nil })
	check(t, "broken fragment", errors.Is(err, ErrPixelData), true)
}

func TestClampInt16(t *testing.T) {
	check(t, "low", clampInt16(-1e9), math.MinInt16)
	check(t, "high", clampInt16(1e9), math.MaxInt16)
	check(t, "rounded", clampInt16(-2.6), -3)
}

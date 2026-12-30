package dicom

import "math"

// Window maps a range of rescaled pixel values to the gray scale.
type Window struct {
	Center, Width float64
}

// defaultCTWindow applies to Hounsfield units when the file has no window.
var defaultCTWindow = Window{Center: 40, Width: 400}

// windowTail is the share of pixels a window computed from the image cuts off at
// each end, so that a few extreme pixels do not flatten the rest.
const windowTail = 0.01

func (w Window) valid() bool {
	return w.Width > 0 && !math.IsInf(w.Width, 0) && !math.IsNaN(w.Center) && !math.IsInf(w.Center, 0)
}

// level is the LINEAR function of PS3.3 section C.11.2.1.2.1, from 0 to 1. That
// one is undefined for a width below 1, where LINEAR_EXACT takes over.
func (w Window) level(v float64) float64 {
	low, high := w.Center-w.Width/2, w.Center+w.Width/2
	if w.Width >= 1 {
		high--
	}
	switch {
	case v <= low:
		return 0
	case v >= high:
		return 1
	default:
		return (v - low) / (high - low)
	}
}

// DefaultWindow returns the window Render uses for a frame when it is given
// none: the first one in the file; else center 40, width 400 for Hounsfield
// units; else, and whenever the file relies on a VOI LUT instead, the 1st to the
// 99th percentile of the frame.
func (in *Instance) DefaultWindow(frame int) (Window, error) {
	t := &in.Tech
	if len(t.WindowCenter) > 0 && len(t.WindowWidth) > 0 {
		if w := (Window{Center: t.WindowCenter[0], Width: t.WindowWidth[0]}); w.valid() {
			return w, nil
		}
	}
	if t.IsHounsfield() && !t.HasVOILUT {
		return defaultCTWindow, nil
	}
	return in.percentileWindow(frame)
}

func (in *Instance) percentileWindow(frame int) (Window, error) {
	counts, _, err := in.levelCounts(frame)
	if err != nil {
		return Window{}, err
	}
	var total int64
	for _, n := range counts {
		total += n
	}
	tail := int64(float64(total) * windowTail)
	first, last := 0, len(counts)-1
	for seen := counts[first]; seen <= tail && first < last; seen += counts[first] {
		first++
	}
	for seen := counts[last]; seen <= tail && last > first; seen += counts[last] {
		last--
	}
	a, b := in.Tech.rescaled(in.pixels.layout.min+first), in.Tech.rescaled(in.pixels.layout.min+last)
	// The LINEAR function reaches full white one unit below center + width/2.
	return Window{Center: (a + b + 1) / 2, Width: math.Abs(b-a) + 1}, nil
}

// levelCounts counts how often each level occurs in a frame. Padding, which is
// not image data (PS3.3 section C.7.5.1.1.2), is counted apart.
func (in *Instance) levelCounts(frame int) (counts []int64, padding int64, err error) {
	l := in.pixels.layout
	counts = make([]int64, l.levels)
	err = in.pixels.eachRow(frame, func(_ int, codes []uint16) error {
		for _, c := range codes {
			counts[c]++
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if p := in.Tech.PixelPaddingValue; p != nil {
		if code := *p - l.min; code >= 0 && code < l.levels {
			padding, counts[code] = counts[code], 0
		}
	}
	return counts, padding, nil
}

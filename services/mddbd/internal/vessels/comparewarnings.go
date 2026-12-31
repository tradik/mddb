package vessels

import (
	"fmt"
	"math"
)

const (
	shortIntervalDays = 180
	unlikeSlices      = 1.5
)

func compareWarnings(before, after *Vessels, opts CompareOptions) []string {
	out := []string{}
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if before.Contrast.State == StateNone {
		add("Neither series holds contrast agent, so only calcium is compared.")
	}
	if before.Contrast.State == StateMixed {
		add("In a mixed phase two scans seldom show the vessels alike. A change can come from the time of the scan.")
	}
	if a, b := before.Contrast.AortaHu.Value, after.Contrast.AortaHu.Value; math.Abs(a-b) > 0.25*math.Max(a, b) && before.Contrast.State != StateNone {
		add("The blood has another density in the two series, which alone changes the diameter of thin vessels and the volume of calcium.")
	}
	if a, b := before.SmallestCalibreMm, after.SmallestCalibreMm; math.Max(a, b) > unlikeSlices*math.Min(a, b) {
		add("The voxels of the two series differ in size, which alone changes diameters and calcium.")
	}
	switch {
	case opts.IntervalDays == 0:
		add("The time between the series is not known, so no change per year is given.")
	case opts.IntervalDays < shortIntervalDays:
		add("The series lie less than half a year apart, so a small error makes a large change per year.")
	}
	return out
}

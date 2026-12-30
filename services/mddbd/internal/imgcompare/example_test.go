package imgcompare_test

import (
	"fmt"

	"mddb/internal/imgcompare"
)

// Four dates, the last one with a larger share of voxels in -20..100 HU.
func ExampleCompare() {
	interval := imgcompare.Interval{Min: -20, Max: 100}
	voxels := map[string]int64{"2025-01-10": 200, "2025-04-12": 204, "2025-07-09": 198, "2025-10-15": 270}
	var points []imgcompare.Series
	for date, n := range voxels {
		points = append(points, imgcompare.Series{
			StudyDate: date, Key: "dicom/" + date, Modality: "CT", BodyPart: "PART-A", Calibrated: true,
			Kernel: "K40", Contrast: imgcompare.ContrastNo, SliceThickness: 1, CoverageMm: 300,
			PixelSpacing: [2]float64{0.8, 0.8}, Orientation: [6]float64{1, 0, 0, 0, 1, 0},
			Measurements: imgcompare.Measurements{
				Intervals:       []imgcompare.IntervalMeasurement{{Interval: interval, Voxels: n, VolumeMm3: float64(n) * 0.64}},
				ReferenceVoxels: 1000,
			},
		})
	}
	result := imgcompare.Compare(points, imgcompare.Options{Intervals: []imgcompare.Interval{interval}})
	fmt.Println(result.Summary.Statement)
	for _, c := range result.Summary.Candidates {
		fmt.Println(c.StudyDate, c.Statement)
	}
	// Output:
	// 1 candidate for review; 4 of 4 points comparable, 0 shown without flags, 0 left out.
	// 2025-10-15 The fraction of voxels in -20..100 HU changed by +36.36 % since 2025-07-09, more than the limit of 20 %. The history is too short for a statistical band. It is a candidate for review.
}

package main

import (
	"slices"

	"mddb/internal/stats"
)

// How the text of a report writes a measure whose error reaches below nothing.

const (
	dicomLongestMm = "maxDiameterMm"
	dicomUpTo      = "up to"
)

// dicomSignedMeasures can be below 0 whatever their unit is. Densities and angles
// always can.
var dicomSignedMeasures = []string{
	"skewness", "differenceHu", "zRobust", "zClassic", "zOfArea", "cnr", "placeZRobust", "placeCnr", "volumeDifferenceMl",
	"offsetForwardMm", "offsetSidewaysMm", "groinAsymmetryMl",
}

func signedMeasure(name, unit string) bool {
	return unit == "HU" || unit == "degrees" || slices.Contains(dicomSignedMeasures, name)
}

// amount is the value with its error. A length of 0 mm +/- 3.4 says that there may be
// less than nothing, so a quantity that cannot be below 0 gets the upper end of its
// error in place of both: "up to 3.4 mm", or "2 mm (up to 5.4 mm)".
func (m *dicomReportMeasure) amount(u *stats.Uncertainty) string {
	if u == nil || signedMeasure(m.Name, m.Unit) {
		return amount(m.Value, m.Unit, u)
	}
	low, high := m.Value-u.PlusMinus, m.Value+u.PlusMinus
	if u.Interval != nil {
		low, high = u.Interval.Low, u.Interval.High
	}
	if high <= m.Value || low > 0 || low == 0 && m.Value > 0 {
		return amount(m.Value, m.Unit, u)
	}
	most := dicomUpTo + " " + amount(stats.Rounded(high, 4), m.Unit, nil)
	if m.Value > 0 {
		most = amount(m.Value, m.Unit, nil) + " (" + most + ")"
	}
	return most + errorSources(u)
}

// plainMeasure is a value of a measure without the sources of its error.
func plainMeasure(name string, value float64, u *stats.Uncertainty) string {
	m := newMeasure(name, value, withoutBasis(u))
	return m.amount(m.Uncertainty)
}

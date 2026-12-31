package main

import (
	"mddb/internal/stats"
)

// dicomMeasureKind is the unit and the definition of a measure. docs/DICOM.md
// lists the same ones: see TestReportMeasuresAreDocumented.
type dicomMeasureKind struct{ unit, meaning string }

// dicomReportCatalog has every name a dicomReportMeasure can have.
var dicomReportCatalog = map[string]dicomMeasureKind{
	"sliceCount":              {"", "Number of slices of the series."},
	"sliceSpacingMm":          {"mm", "Distance between the centres of two slices."},
	"sliceThicknessMm":        {"mm", "Thickness of a slice as the scanner states it."},
	"pixelRowsMm":             {"mm", "Distance between two rows of pixels."},
	"pixelColumnsMm":          {"mm", "Distance between two columns of pixels."},
	"tubeVoltageKv":           {"kV", "Peak voltage of the X-ray tube. The density of tissue depends on it."},
	"noiseSdHu":               {"HU", "Noise of the scan: median standard deviation within blocks of 8 mm of an organ."},
	"voxels":                  {"", "Number of voxels measured."},
	"volumeMl":                {"ml", "Volume of the voxels inside the outline."},
	"stoneLargestDiameterMm":  {"mm", "Largest distance between two places of a dense focus of a kidney, measured as a possible stone."},
	"stoneVolumeMm3":          {"mm3", "Volume of the focus measured as a possible stone."},
	"stoneEllipsoidVolumeMm3": {"mm3", "Volume of an ellipsoid with the three diameters along the axes of the patient, as published scores use it."},
	"stoneMeanHu":             {"HU", "Mean density of the focus. A small focus reads less dense than it is, which its error allows for."},
	"stoneCoreHu":             {"HU", "Mean density of the focus without its outermost voxels."},
	"stoneMaxHu":              {"HU", "Highest density of the focus."},
	"skinDistanceMm":          {"mm", "Mean distance from the focus to the skin along three lines: to the side, obliquely and to the back."},
	"skinDistanceSpreadMm":    {"mm", "Longest less shortest of these three lines."},
	"volumeMm3":               {"mm3", "Volume of the voxels above the middle between the focus and the organ."},
	"meanHu":                  {"HU", "Mean density. 0 HU is water, -1000 HU is air."},
	"sdHu":                    {"HU", "Standard deviation of the density."},
	"medianHu":                {"HU", "Median density."},
	"robustSdHu":              {"HU", "1.4826 times the median distance from the median: a standard deviation that a few extreme voxels do not change."},
	"iqrHu":                   {"HU", "Interquartile range: the 75th less the 25th percentile."},
	"p5Hu":                    {"HU", "5th percentile of the density."},
	"p25Hu":                   {"HU", "25th percentile of the density."},
	"p75Hu":                   {"HU", "75th percentile of the density."},
	"p95Hu":                   {"HU", "95th percentile of the density."},
	"minHu":                   {"HU", "Lowest density."},
	"maxHu":                   {"HU", "Highest density."},
	"cv":                      {"", "Coefficient of variation: standard deviation over mean."},
	"skewness":                {"", "Asymmetry of the distribution of the density. 0 is symmetric, above 0 has a tail to the dense side."},
	"extentColumnsMm":         {"mm", "Extent along the columns, from side to side in an axial scan."},
	"extentRowsMm":            {"mm", "Extent along the rows, from front to back in an axial scan."},
	"extentSlicesMm":          {"mm", "Extent across the slices."},
	"surfaceMm2":              {"mm2", "Area of the surface."},
	"sphericity":              {"", "Surface of a ball of the same volume over the surface. 1 is a ball."},
	"maxDiameterMm":           {"mm", "Longest diameter in any direction."},
	"coreHu":                  {"HU", "Density of the dense part of a focus. A small focus looks less dense than it is."},
	"differenceHu":            {"HU", "Mean of the part less the median of the organ."},
	"zRobust":                 {"", "Difference from the median of the organ in robust standard deviations."},
	"zClassic":                {"", "Difference from the mean of the organ in standard deviations."},
	"zOfArea":                 {"", "Difference of the averages over 6 mm from those of the organ, in robust standard deviations."},
	"surroundMeanHu":          {"HU", "Mean density of the tissue next to the part."},
	"cnr":                     {"", "Contrast-to-noise ratio: difference from the tissue next to the part over the noise of the scan."},
	"noveltyScore":            {"", "How unlike the compared cubes a region is, in robust standard deviations of their distances."},
	"liverTissueMeanHu":       {"HU", "Mean density of the liver more than 5 mm below its surface, without vessels and foci."},
	"spleenMeanHu":            {"HU", "Mean density of the spleen, measured like the liver."},
	"pancreasBodyThicknessMm": {"mm", "Diameter of the largest ball that fits into the half of the outlined pancreas at the middle of the body."},
	"pancreasTailThicknessMm": {"mm", "Diameter of the largest ball that fits into the half of the outlined pancreas at the side of the body."},
	"pancreasMinusSpleenHu":   {"HU", "Density of the outlined pancreas less that of the spleen in the same series. Fat between the lobes of the pancreas lowers it."},
	"liverMinusSpleenHu":      {"HU", "Density of the liver less that of the spleen. Without contrast agent a healthy liver is usually the denser of the two."},
	"liverToSpleenRatio":      {"", "Density of the liver over that of the spleen."},
	"partSpreadHu":            {"HU", "Largest less smallest median of the four parts of the liver."},
	"displacementMm":          {"mm", "Distance from the place at the date before, after the outlines were laid on each other."},
	"placePeakHu":             {"HU", "Highest average over about 2 mm at the place of the focus in this scan."},
	"placeDifferenceHu":       {"HU", "That average less the median of the tissue around the place."},
	"placeZRobust":            {"", "The same difference in robust standard deviations of the tissue around the place."},
	"placeCnr":                {"", "The same difference over the noise of the scan."},
	"placeRadiusMm":           {"mm", "Radius searched around the place, with the error of the place."},
	"volumeDifferenceMl":      {"ml", "Volume of the left less that of the right kidney."},
	"volumeRatio":             {"", "Volume of the left over that of the right kidney."},
	"meanDifferenceHu":        {"HU", "Mean density of the left less that of the right kidney."},

	"vertebraeMeasured":      {"", "Number of vertebral bodies measured."},
	"levelsToReview":         {"", "Number of measurements of the spine that reached a limit."},
	"aortaMaxMm":             {"mm", "Largest diameter of the aorta, across its axis and with its wall."},
	"aortaLengthMm":          {"mm", "Length of the axis of the aorta in the scan."},
	"aortaTortuosity":        {"", "Length of the axis of the aorta over the distance between its ends. 1 is straight."},
	"aortaCalciumMm3":        {"mm3", "Volume of the calcium in the wall of the aorta."},
	"aortaCalciumScore":      {"", "Calcium score of the aorta: area of the calcium weighted by its highest density."},
	"bodyAreaCm2":            {"cm2", "Area of the trunk in the slice, without the arms."},
	"circumferenceMm":        {"mm", "Circumference of the trunk."},
	"subcutaneousFatCm2":     {"cm2", "Area of the fat between the skin and the muscles."},
	"visceralFatCm2":         {"cm2", "Area of the fat inside the muscles of the abdomen."},
	"visceralToSubcutaneous": {"", "Area of the visceral fat over that of the subcutaneous fat."},
	"intermuscularFatCm2":    {"cm2", "Area of the fat between and in the muscles."},
	"muscleCm2":              {"cm2", "Area of the muscles."},
	"muscleMeanHu":           {"HU", "Mean density of the muscles. More fat in a muscle lowers it."},
	"anteroposteriorMm":      {"mm", "Depth of the trunk from front to back."},
	"transverseMm":           {"mm", "Width of the trunk from side to side."},
	"trunkVolumeMl":          {"ml", "Volume of the trunk over the measured part of the abdomen."},
	"subcutaneousFatMl":      {"ml", "Volume of the fat between the skin and the muscles over the same part."},
	"visceralFatMl":          {"ml", "Volume of the fat inside the muscles over the same part."},

	"vertebraHeightFrontMm":  {"mm", "Height of a vertebral body near its front edge."},
	"vertebraHeightMiddleMm": {"mm", "Height of a vertebral body in the middle."},
	"vertebraHeightBackMm":   {"mm", "Height of a vertebral body near its back edge."},
	"vertebraDensityHu":      {"HU", "Mean density inside a vertebral body, away from its hard shell."},
	"canalDepthMm":           {"mm", "Depth of the spinal canal from front to back behind a vertebral body, where it is narrowest."},
	"rimUpperMm":             {"mm", "How far bone reaches beyond the expected outline at the upper edge of a vertebral body."},
	"rimLowerMm":             {"mm", "How far bone reaches beyond the expected outline at the lower edge of a vertebral body."},
	"discHeightFrontMm":      {"mm", "Height of a disc space near the front."},
	"discHeightMiddleMm":     {"mm", "Height of a disc space in the middle."},
	"discHeightBackMm":       {"mm", "Height of a disc space near the back."},
	"discGasMl":              {"ml", "Volume of gas in a disc space."},
	"discCalciumMl":          {"ml", "Volume of calcium in a disc space."},
	"offsetForwardMm":        {"mm", "How far a vertebral body lies in front of the one below; below 0 it lies behind it."},
	"offsetSidewaysMm":       {"mm", "How far a vertebral body lies to the left of the one below; below 0 it lies to the right."},
	"curveSagittalDegrees":   {"degrees", "Angle between the ends of a part of the spine, seen from the side."},
	"curveCoronalDegrees":    {"degrees", "Angle between the ends of a part of the spine, seen from the front."},

	"aortaPartMaxMm":        {"mm", "Largest diameter of a part of the aorta."},
	"aortaPartEquivalentMm": {"mm", "Diameter of a circle with the area of the cross-section of a part of the aorta."},
	"aortaPartCalciumMm3":   {"mm3", "Volume of the calcium in the wall of a part of the aorta."},
	"iliacMaxMm":            {"mm", "Largest diameter of a common iliac artery."},
	"wallPlacesToReview":    {"", "Number of places suggested for review in the abdominal wall."},
	"wallUnclearPlaces":     {"", "Number of places where the wall cannot be followed. They are no suggestions."},
	"wallAssessedShare":     {"", "Part of the front and the sides of the abdominal wall that was looked at, from 0 to 1."},
	"midlineWidestMm":       {"mm", "Largest distance between the rectus muscles, as the median over 20 mm of height."},
	"midlineMedianMm":       {"mm", "Median distance between the rectus muscles."},
	"groinLeftCalibreMm":    {"mm", "Diameter of the thickest structure in the fat of the left groin. The normal cord counts too."},
	"groinRightCalibreMm":   {"mm", "Diameter of the thickest structure in the fat of the right groin. The normal cord counts too."},
	"groinAsymmetryMl":      {"ml", "Volume of the structures in the left groin less that in the right groin."},
	"openingWidthMm":        {"mm", "Width of an opening in the layer of muscle and fascia."},
	"openingLengthMm":       {"mm", "Length of an opening in the layer of muscle and fascia."},
	"openingAreaCm2":        {"cm2", "Area of an opening in the layer of muscle and fascia."},
	"protrusionMl":          {"ml", "Volume of what lies beyond the layer of muscle and fascia at a place."},
	"protrusionHeightMm":    {"mm", "How far it reaches beyond the layer."},
	"protrusionWidthMm":     {"mm", "Width of what lies beyond the layer."},
	"protrusionLengthMm":    {"mm", "Length of what lies beyond the layer."},
	"openingToProtrusion":   {"", "Width of an opening over the width of what lies beyond it."},
	"groinCalibreMm":        {"mm", "Diameter of the thickest structure in the fat of a groin at a place to review."},
	"groinExcessMl":         {"ml", "By how much a groin holds more than the other one."},
	"hiatusAboveMm":         {"mm", "How far more gas or fat than usual reaches above the opening of the diaphragm for the oesophagus."},
	"hiatusWidthMm":         {"mm", "Width of the opening of the diaphragm for the oesophagus."},

	"bowelTracedShare":    {"", "Part of what may be bowel that was followed, from 0 to 1. Nothing is known about the rest."},
	"bowelPlacesToReview": {"", "Number of places suggested for review in the bowel."},
	"bowelGasMl":          {"ml", "Volume of the gas in the bowel. It changes from hour to hour."},
	"bowelFluidMl":        {"ml", "Volume of the fluid below gas in the bowel. Fluid in loops without gas is not counted."},
	"bowelDenseMl":        {"ml", "Volume of stool and contrast agent in the bowel."},
	"gasOutsideBowelMl":   {"ml", "Volume of the gas around which no wall of bowel shows."},
	"gasFluidLevels":      {"", "Number of level borders between gas and fluid."},
	"bowelOutpouchings":   {"", "Number of small bulges on parts like large bowel."},
	"bowelCalibreMm":      {"mm", "Largest diameter of the lumen, of a circle with the same area."},
	"bowelCalibreRatio":   {"", "Calibre of the wide side of an abrupt change over that of the narrow side."},
	"bowelWiderSideMm":    {"mm", "Calibre on the wide side of an abrupt change."},
	"bowelNarrowerSideMm": {"mm", "Calibre on the narrow side of an abrupt change."},
	"bowelCount":          {"", "Number of gas-fluid levels or outpouchings at a place."},
	"bowelWidestLevelMm":  {"mm", "Width of the widest gas-fluid level."},
	"bowelGasPocketMl":    {"ml", "Volume of a pocket of gas without a wall around it."},
	"bowelLargestMm":      {"mm", "Largest extent of a pocket of gas or an outpouching."},
	"bowelWallMm":         {"mm", "Median thickness of the wall of a wide part of the bowel."},
	"bowelFatHu":          {"HU", "Mean density of the fat around a part of the bowel."},
	"bowelFatElsewhereHu": {"HU", "Mean density of the fat of the same person far from the bowel."},
	"bowelFatRiseHu":      {"HU", "Difference of the two densities."},

	"vesselPlacesToReview":   {"", "Number of places suggested for review in the vessels."},
	"vesselSmallestMm":       {"mm", "Smallest diameter the scan can support. A narrowing that leaves less is not measured."},
	"vesselDensityHu":        {"HU", "Mean density of the blood."},
	"vesselCalciumMm3":       {"mm3", "Volume of the calcium in the walls of vessels other than the aorta."},
	"vesselFollowedMm":       {"mm", "Length of the vessels that were followed. Smaller vessels, and what lies beyond the ends, were not looked at."},
	"vesselOriginMm":         {"mm", "Usual diameter from 3 to 12 mm behind the origin, of a circle with the same area."},
	"vesselTypicalMm":        {"mm", "Usual diameter of the whole vessel, of a circle with the same area."},
	"vesselNarrowestPercent": {"%", "How much smaller the diameter is at the narrowest place than that of the same vessel before and behind."},
	"vesselCalibreMm":        {"mm", "Diameter at a place along the vessel, of a circle with the same area."},

	"appendixDiameterMm":      {"mm", "Largest outer diameter of the tube that may be the appendix, of a circle with the same area."},
	"appendixLengthMm":        {"mm", "Length of the tube along its middle, as far as it was followed. It may go on beyond that."},
	"appendixWallMm":          {"mm", "Thickness of its wall, only where the scan can resolve it."},
	"appendixFatHu":           {"HU", "Mean density of the fat around the tube."},
	"appendixFatDifferenceHu": {"HU", "Fat around the tube less fat elsewhere in the same scan."},
	"appendixDenseLongestMm":  {"mm", "Longest diameter of a dense object inside the tube."},
	"appendixDenseHu":         {"HU", "Mean density of a dense object inside the tube."},

	"enthesisPlacesToReview":       {"", "Number of dense places at the attachments of tendons suggested for review."},
	"enthesisLongestMm":            {"mm", "Longest diameter of a dense focus at an attachment."},
	"enthesisVolumeMm3":            {"mm3", "Volume of a dense focus at an attachment."},
	"enthesisMeanHu":               {"HU", "Mean density of a dense focus at an attachment."},
	"enthesisToBoneMm":             {"mm", "Smallest distance between a dense focus and the bone."},
	"iliopsoasAreaCm2":             {"cm2", "Cross-section of the iliopsoas muscle at the level the section names."},
	"iliopsoasMeanHu":              {"HU", "Mean density of the iliopsoas muscle at that level."},
	"iliopsoasAreaDifferenceCm2":   {"cm2", "Cross-section of the left less the right iliopsoas muscle."},
	"iliopsoasDensityDifferenceHu": {"HU", "Density of the left less the right iliopsoas muscle."},

	"ageYears":              {"years", "Age at the study, from the year of birth. Before the birthday the patient is one year younger."},
	"bodyMassIndex":         {"kg/m2", "Weight over the square of the height, both stated."},
	"bodySurfaceAreaM2":     {"m2", "Surface of the body, estimated from the stated height and weight by the formula of Mosteller."},
	"organVolumeIndex":      {"ml/m2", "Volume of an organ over the body surface area."},
	"aortaSurfaceIndex":     {"mm/m2", "Largest diameter of the aorta over the body surface area."},
	"aortaHeightIndex":      {"mm/m", "Largest diameter of the aorta over the height."},
	"muscleIndex":           {"cm2/m2", "Area of the muscles in the slice over the square of the height."},
	"subcutaneousFatIndex":  {"cm2/m2", "Area of the subcutaneous fat over the square of the height."},
	"visceralFatIndex":      {"cm2/m2", "Area of the visceral fat over the square of the height."},
	"intermuscularFatIndex": {"cm2/m2", "Area of the fat between and in the muscles over the square of the height."},
}

// dicomReportTerms are explained in every report.
var dicomReportTerms = []dicomReportExplanation{
	{"uncertainty", "The true value is expected within this distance from the measured one. basis lists the sources of error, which add by their squares."},
	{"ci95", "95 % confidence interval of a mean or a slope."},
	{"beyondMeasurementError", "true when a difference is larger than its uncertainty. A smaller one says nothing."},
	{"perYear", "The difference between two dates over the time between them. It says nothing about the time after them."},
	{"slopePerYear", "Slope of a straight line through at least 3 dates, with its standard error."},
	{"confidence", "How clearly the rules of a suggestion are met, from 0 to 1. It is not the probability of a finding."},
	{"expectedFalseMarkRate", "Part of comparable places that would be marked in the same way. upper95 is the highest rate that fits the count."},
	{"percentile", "Part of the compared cubes with a lower score, in percent."},
	{"referenceSize", "Number of cubes of 16 mm an organ was compared with."},
	{"classification", "Found [detected]: the focus was found at this date. Denser place [raisedDensity]: it was not found, and its place is denser than the tissue around it. " +
		"Not found [notRaised]: its place is like the tissue around it. Not assessable [notAssessable]: the scan cannot tell."},
}

// dicomReportLimits are what the reader has to know about any report.
var dicomReportLimits = []string{
	"Only organs with a mask are measured, and the spine, the aorta, the body, the abdominal wall, the bowel, the vessels, the appendix and the attachments of tendons when they have a section. Everything outside them, and every organ that is not listed, was not looked at.",
	"That nothing is listed does not mean that nothing is there: lesions as dense as the organ, small ones and those at a border are missed.",
	"Findings are listed by density, place and shape. What a finding is has to be decided by a clinician.",
	"The uncertainties are worked out from the scan. They do not include an outline that is wrong as a whole.",
	"The methods were checked on synthetic volumes. They are not validated in a clinical study, and the software is no medical device.",
}

const dicomReportDisclaimer = "Decision support for a clinician. The report contains measurements and suggestions and is no diagnosis."

// newMeasure rounds nothing: the value comes as the module answers it elsewhere.
func newMeasure(name string, value float64, u *stats.Uncertainty) dicomReportMeasure {
	return dicomReportMeasure{Name: name, Value: value, Unit: dicomReportCatalog[name].unit, Uncertainty: u}
}

// against sets a measure against a limit.
func (m dicomReportMeasure) against(name string, value float64) dicomReportMeasure {
	m.ComparedWith = &dicomReportLimit{name, value}
	return m
}

// dicomMeasures collects measures; add leaves out one that is not known.
type dicomMeasures []dicomReportMeasure

func (l *dicomMeasures) add(name string, value *float64, u *stats.Uncertainty) {
	if value != nil {
		*l = append(*l, newMeasure(name, *value, u))
	}
}

// addDensity adds the description of a set of voxels.
func (l *dicomMeasures) addDensity(d *stats.Density, ofMean *stats.Uncertainty) {
	mean := newMeasure("meanHu", d.Mean, ofMean)
	mean.CI95 = d.MeanCI95
	*l = append(*l, newMeasure("voxels", float64(d.Voxels), nil), mean)
	p := &d.Percentiles
	for _, m := range []struct {
		name  string
		value float64
	}{
		{"sdHu", d.SD}, {"medianHu", d.Median}, {"robustSdHu", d.RobustSD}, {"iqrHu", d.IQR}, {"p5Hu", p.P5}, {"p25Hu", p.P25},
		{"p75Hu", p.P75}, {"p95Hu", p.P95}, {"minHu", d.Min}, {"maxHu", d.Max}, {"skewness", d.Skewness},
	} {
		*l = append(*l, newMeasure(m.name, m.value, nil))
	}
	l.add("cv", d.CV, nil)
}

func (l *dicomMeasures) addDeviation(d *stats.Deviation) {
	l.add("zRobust", d.ZRobust, nil)
	l.add("zClassic", d.ZClassic, nil)
	l.add("surroundMeanHu", d.SurroundMeanHu, nil)
	l.add("cnr", d.CNR, nil)
}

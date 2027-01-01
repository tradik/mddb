package main

import (
	"mddb/internal/stats"
)

// dicomMeasureKind is the unit and the definition of a measure. docs/DICOM.md
// lists the same ones: see TestReportMeasuresAreDocumented.
type dicomMeasureKind struct {
	unit, meaning string
	// signed is true for what can be below 0: a density, an angle, an offset, and a
	// difference or a ratio of such numbers. It decides how the error is written:
	// see (*dicomReportMeasure).amount.
	signed bool
}

// Every measure of the catalogue says which of the two it is.
const (
	signed      = true
	notNegative = false
)

// dicomUnitAreaIndex is the unit of an area over the square of the height.
const dicomUnitAreaIndex = "cm2/m2"

// dicomReportCatalog has every name a dicomReportMeasure can have.
var dicomReportCatalog = map[string]dicomMeasureKind{
	"sliceCount":              {"", "Number of slices of the series.", notNegative},
	"sliceSpacingMm":          {"mm", "Distance between the centres of two slices.", notNegative},
	"sliceThicknessMm":        {"mm", "Thickness of a slice as the scanner states it.", notNegative},
	"pixelRowsMm":             {"mm", "Distance between two rows of pixels.", notNegative},
	"pixelColumnsMm":          {"mm", "Distance between two columns of pixels.", notNegative},
	"tubeVoltageKv":           {"kV", "Peak voltage of the X-ray tube. The density of tissue depends on it.", notNegative},
	"noiseSdHu":               {"HU", "Noise of the scan: median standard deviation within blocks of 8 mm of an organ.", notNegative},
	"voxels":                  {"", "Number of voxels measured.", notNegative},
	"volumeMl":                {"ml", "Volume of the voxels inside the outline.", notNegative},
	"stoneLargestDiameterMm":  {"mm", "Largest distance between two places of a dense focus of a kidney, measured as a possible stone.", notNegative},
	"stoneVolumeMm3":          {"mm3", "Volume of the focus measured as a possible stone.", notNegative},
	"stoneEllipsoidVolumeMm3": {"mm3", "Volume of an ellipsoid with the three diameters along the axes of the patient, as published scores use it.", notNegative},
	"stoneMeanHu":             {"HU", "Mean density of the focus. A small focus reads less dense than it is, which its error allows for.", signed},
	"stoneCoreHu":             {"HU", "Mean density of the focus without its outermost voxels.", signed},
	"stoneMaxHu":              {"HU", "Highest density of the focus.", signed},
	"skinDistanceMm":          {"mm", "Mean distance from the focus to the skin along three lines: to the side, obliquely and to the back.", notNegative},
	"skinDistanceSpreadMm":    {"mm", "Longest less shortest of these three lines.", notNegative},
	"volumeMm3":               {"mm3", "Volume of the voxels above the middle between the focus and the organ.", notNegative},
	"meanHu":                  {"HU", "Mean density. 0 HU is water, -1000 HU is air.", signed},
	"sdHu":                    {"HU", "Standard deviation of the density.", notNegative},
	"medianHu":                {"HU", "Median density.", signed},
	"robustSdHu":              {"HU", "1.4826 times the median distance from the median: a standard deviation that a few extreme voxels do not change.", notNegative},
	"iqrHu":                   {"HU", "Interquartile range: the 75th less the 25th percentile.", notNegative},
	"p5Hu":                    {"HU", "5th percentile of the density.", signed},
	"p25Hu":                   {"HU", "25th percentile of the density.", signed},
	"p75Hu":                   {"HU", "75th percentile of the density.", signed},
	"p95Hu":                   {"HU", "95th percentile of the density.", signed},
	"minHu":                   {"HU", "Lowest density.", signed},
	"maxHu":                   {"HU", "Highest density.", signed},
	"cv":                      {"", "Coefficient of variation: standard deviation over mean.", signed},
	"skewness":                {"", "Asymmetry of the distribution of the density. 0 is symmetric, above 0 has a tail to the dense side.", signed},
	"extentColumnsMm":         {"mm", "Extent along the columns, from side to side in an axial scan.", notNegative},
	"extentRowsMm":            {"mm", "Extent along the rows, from front to back in an axial scan.", notNegative},
	"extentSlicesMm":          {"mm", "Extent across the slices.", notNegative},
	"surfaceMm2":              {"mm2", "Area of the surface.", notNegative},
	"sphericity":              {"", "Surface of a ball of the same volume over the surface. 1 is a ball.", notNegative},
	"maxDiameterMm":           {"mm", "Longest diameter in any direction.", notNegative},
	"coreHu":                  {"HU", "Density of the dense part of a focus. A small focus looks less dense than it is.", signed},
	"differenceHu":            {"HU", "Mean of the part less the median of the organ.", signed},
	"zRobust":                 {"", "Difference from the median of the organ in robust standard deviations.", signed},
	"zClassic":                {"", "Difference from the mean of the organ in standard deviations.", signed},
	"zOfArea":                 {"", "Difference of the averages over 6 mm from those of the organ, in robust standard deviations.", signed},
	"surroundMeanHu":          {"HU", "Mean density of the tissue next to the part.", signed},
	"cnr":                     {"", "Contrast-to-noise ratio: difference from the tissue next to the part over the noise of the scan.", signed},
	"noveltyScore":            {"", "How unlike the compared cubes a region is, in robust standard deviations of their distances.", signed},
	"liverTissueMeanHu":       {"HU", "Mean density of the liver more than 5 mm below its surface, without vessels and foci.", signed},
	"spleenMeanHu":            {"HU", "Mean density of the spleen, measured like the liver.", signed},
	"pancreasBodyThicknessMm": {"mm", "Diameter of the largest ball that fits into the half of the outlined pancreas at the middle of the body.", notNegative},
	"pancreasTailThicknessMm": {"mm", "Diameter of the largest ball that fits into the half of the outlined pancreas at the side of the body.", notNegative},
	"pancreasMinusSpleenHu":   {"HU", "Density of the outlined pancreas less that of the spleen in the same series. Fat between the lobes of the pancreas lowers it.", signed},
	"liverMinusSpleenHu":      {"HU", "Density of the liver less that of the spleen. Without contrast agent a healthy liver is usually the denser of the two.", signed},
	"liverToSpleenRatio":      {"", "Density of the liver over that of the spleen.", signed},
	"partSpreadHu":            {"HU", "Largest less smallest median of the four parts of the liver.", notNegative},
	"displacementMm":          {"mm", "Distance from the place at the date before, after the outlines were laid on each other.", notNegative},
	"placePeakHu":             {"HU", "Highest average over about 2 mm at the place of the focus in this scan.", signed},
	"placeDifferenceHu":       {"HU", "That average less the median of the tissue around the place.", signed},
	"placeZRobust":            {"", "The same difference in robust standard deviations of the tissue around the place.", signed},
	"placeCnr":                {"", "The same difference over the noise of the scan.", signed},
	"placeRadiusMm":           {"mm", "Radius searched around the place, with the error of the place.", notNegative},
	"volumeDifferenceMl":      {"ml", "Volume of the left less that of the right kidney.", signed},
	"volumeRatio":             {"", "Volume of the left over that of the right kidney.", notNegative},
	"meanDifferenceHu":        {"HU", "Mean density of the left less that of the right kidney.", signed},

	"vertebraeMeasured":      {"", "Number of vertebral bodies measured.", notNegative},
	"levelsToReview":         {"", "Number of measurements of the spine that reached a limit.", notNegative},
	"aortaMaxMm":             {"mm", "Largest diameter of the aorta, across its axis and with its wall.", notNegative},
	"aortaLengthMm":          {"mm", "Length of the axis of the aorta in the scan.", notNegative},
	"aortaTortuosity":        {"", "Length of the axis of the aorta over the distance between its ends. 1 is straight.", notNegative},
	"aortaCalciumMm3":        {"mm3", "Volume of the calcium in the wall of the aorta.", notNegative},
	"aortaCalciumScore":      {"", "Calcium score of the aorta: area of the calcium weighted by its highest density.", notNegative},
	"bodyAreaCm2":            {"cm2", "Area of the trunk in the slice, without the arms.", notNegative},
	"circumferenceMm":        {"mm", "Circumference of the trunk.", notNegative},
	"subcutaneousFatCm2":     {"cm2", "Area of the fat between the skin and the muscles.", notNegative},
	"visceralFatCm2":         {"cm2", "Area of the fat inside the muscles of the abdomen.", notNegative},
	"visceralToSubcutaneous": {"", "Area of the visceral fat over that of the subcutaneous fat.", notNegative},
	"intermuscularFatCm2":    {"cm2", "Area of the fat between and in the muscles.", notNegative},
	"muscleCm2":              {"cm2", "Area of the muscles.", notNegative},
	"muscleMeanHu":           {"HU", "Mean density of the muscles. More fat in a muscle lowers it.", signed},
	"anteroposteriorMm":      {"mm", "Depth of the trunk from front to back.", notNegative},
	"transverseMm":           {"mm", "Width of the trunk from side to side.", notNegative},
	"trunkVolumeMl":          {"ml", "Volume of the trunk over the measured part of the abdomen.", notNegative},
	"subcutaneousFatMl":      {"ml", "Volume of the fat between the skin and the muscles over the same part.", notNegative},
	"visceralFatMl":          {"ml", "Volume of the fat inside the muscles over the same part.", notNegative},

	"vertebraHeightFrontMm":  {"mm", "Height of a vertebral body near its front edge.", notNegative},
	"vertebraHeightMiddleMm": {"mm", "Height of a vertebral body in the middle.", notNegative},
	"vertebraHeightBackMm":   {"mm", "Height of a vertebral body near its back edge.", notNegative},
	"vertebraDensityHu":      {"HU", "Mean density inside a vertebral body, away from its hard shell.", signed},
	"canalDepthMm":           {"mm", "Depth of the spinal canal from front to back behind a vertebral body, where it is narrowest.", notNegative},
	"rimUpperMm":             {"mm", "How far bone reaches beyond the expected outline at the upper edge of a vertebral body.", notNegative},
	"rimLowerMm":             {"mm", "How far bone reaches beyond the expected outline at the lower edge of a vertebral body.", notNegative},
	"discHeightFrontMm":      {"mm", "Height of a disc space near the front.", notNegative},
	"discHeightMiddleMm":     {"mm", "Height of a disc space in the middle.", notNegative},
	"discHeightBackMm":       {"mm", "Height of a disc space near the back.", notNegative},
	"discGasMl":              {"ml", "Volume of gas in a disc space.", notNegative},
	"discCalciumMl":          {"ml", "Volume of calcium in a disc space.", notNegative},
	"offsetForwardMm":        {"mm", "How far a vertebral body lies in front of the one below; below 0 it lies behind it.", signed},
	"offsetSidewaysMm":       {"mm", "How far a vertebral body lies to the left of the one below; below 0 it lies to the right.", signed},
	"curveSagittalDegrees":   {"degrees", "Angle between the ends of a part of the spine, seen from the side.", signed},
	"curveCoronalDegrees":    {"degrees", "Angle between the ends of a part of the spine, seen from the front.", signed},

	"aortaPartMaxMm":        {"mm", "Largest diameter of a part of the aorta.", notNegative},
	"aortaPartEquivalentMm": {"mm", "Diameter of a circle with the area of the cross-section of a part of the aorta.", notNegative},
	"aortaPartCalciumMm3":   {"mm3", "Volume of the calcium in the wall of a part of the aorta.", notNegative},
	"iliacMaxMm":            {"mm", "Largest diameter of a common iliac artery.", notNegative},
	"wallPlacesToReview":    {"", "Number of places suggested for review in the abdominal wall.", notNegative},
	"wallUnclearPlaces":     {"", "Number of places where the wall cannot be followed. They are no suggestions.", notNegative},
	"wallAssessedShare":     {"", "Part of the front and the sides of the abdominal wall that was looked at, from 0 to 1.", notNegative},
	"midlineWidestMm":       {"mm", "Largest distance between the rectus muscles, as the median over 20 mm of height.", notNegative},
	"midlineMedianMm":       {"mm", "Median distance between the rectus muscles.", notNegative},
	"groinLeftCalibreMm":    {"mm", "Diameter of the thickest structure in the fat of the left groin. The normal cord counts too.", notNegative},
	"groinRightCalibreMm":   {"mm", "Diameter of the thickest structure in the fat of the right groin. The normal cord counts too.", notNegative},
	"groinAsymmetryMl":      {"ml", "Volume of the structures in the left groin less that in the right groin.", signed},
	"openingWidthMm":        {"mm", "Width of an opening in the layer of muscle and fascia.", notNegative},
	"openingLengthMm":       {"mm", "Length of an opening in the layer of muscle and fascia.", notNegative},
	"openingAreaCm2":        {"cm2", "Area of an opening in the layer of muscle and fascia.", notNegative},
	"protrusionMl":          {"ml", "Volume of what lies beyond the layer of muscle and fascia at a place.", notNegative},
	"protrusionHeightMm":    {"mm", "How far it reaches beyond the layer.", notNegative},
	"protrusionWidthMm":     {"mm", "Width of what lies beyond the layer.", notNegative},
	"protrusionLengthMm":    {"mm", "Length of what lies beyond the layer.", notNegative},
	"openingToProtrusion":   {"", "Width of an opening over the width of what lies beyond it.", notNegative},
	"groinCalibreMm":        {"mm", "Diameter of the thickest structure in the fat of a groin at a place to review.", notNegative},
	"groinExcessMl":         {"ml", "By how much a groin holds more than the other one.", signed},
	"hiatusAboveMm":         {"mm", "How far more gas or fat than usual reaches above the opening of the diaphragm for the oesophagus.", notNegative},
	"hiatusWidthMm":         {"mm", "Width of the opening of the diaphragm for the oesophagus.", notNegative},
	"separationWidthMm":     {"mm", "Largest distance between the rectus muscles in a part of the midline to review.", notNegative},
	"separationLengthMm":    {"mm", "Height of a part of the midline over which the rectus muscles are farther apart than the reference.", notNegative},

	"bowelTracedShare":    {"", "Part of what may be bowel that was followed, from 0 to 1. Nothing is known about the rest.", notNegative},
	"bowelPlacesToReview": {"", "Number of places suggested for review in the bowel.", notNegative},
	"bowelGasMl":          {"ml", "Volume of the gas in the bowel. It changes from hour to hour.", notNegative},
	"bowelFluidMl":        {"ml", "Volume of the fluid below gas in the bowel. Fluid in loops without gas is not counted.", notNegative},
	"bowelDenseMl":        {"ml", "Volume of stool and contrast agent in the bowel.", notNegative},
	"gasOutsideBowelMl":   {"ml", "Volume of the gas around which no wall of bowel shows.", notNegative},
	"gasFluidLevels":      {"", "Number of level borders between gas and fluid.", notNegative},
	"bowelOutpouchings":   {"", "Number of small bulges on parts like large bowel.", notNegative},
	"bowelCalibreMm":      {"mm", "Largest diameter of the lumen, of a circle with the same area.", notNegative},
	"bowelCalibreRatio":   {"", "Calibre of the wide side of an abrupt change over that of the narrow side.", notNegative},
	"bowelWiderSideMm":    {"mm", "Calibre on the wide side of an abrupt change.", notNegative},
	"bowelNarrowerSideMm": {"mm", "Calibre on the narrow side of an abrupt change.", notNegative},
	"bowelCount":          {"", "Number of gas-fluid levels or outpouchings at a place.", notNegative},
	"bowelWidestLevelMm":  {"mm", "Width of the widest gas-fluid level.", notNegative},
	"bowelGasPocketMl":    {"ml", "Volume of a pocket of gas without a wall around it.", notNegative},
	"bowelLargestMm":      {"mm", "Largest extent of a pocket of gas or an outpouching.", notNegative},
	"bowelWallMm":         {"mm", "Median thickness of the wall of a wide part of the bowel.", notNegative},
	"bowelFatHu":          {"HU", "Mean density of the fat around a part of the bowel.", signed},
	"bowelFatElsewhereHu": {"HU", "Mean density of the fat of the same person far from the bowel.", signed},
	"bowelFatRiseHu":      {"HU", "Difference of the two densities.", signed},

	"vesselPlacesToReview":   {"", "Number of places suggested for review in the vessels.", notNegative},
	"vesselSmallestMm":       {"mm", "Smallest diameter the scan can support. A narrowing that leaves less is not measured.", notNegative},
	"vesselDensityHu":        {"HU", "Mean density of the blood.", signed},
	"vesselCalciumMm3":       {"mm3", "Volume of the calcium in the walls of vessels other than the aorta.", notNegative},
	"vesselFollowedMm":       {"mm", "Length of the vessels that were followed. Smaller vessels, and what lies beyond the ends, were not looked at.", notNegative},
	"vesselOriginMm":         {"mm", "Usual diameter from 3 to 12 mm behind the origin, of a circle with the same area.", notNegative},
	"vesselTypicalMm":        {"mm", "Usual diameter of the whole vessel, of a circle with the same area.", notNegative},
	"vesselNarrowestPercent": {"%", "How much smaller the diameter is at the narrowest place than that of the same vessel before and behind.", signed},
	"vesselCalibreMm":        {"mm", "Diameter at a place along the vessel, of a circle with the same area.", notNegative},

	"appendixDiameterMm":      {"mm", "Largest outer diameter of the tube that may be the appendix, of a circle with the same area.", notNegative},
	"appendixLengthMm":        {"mm", "Length of the tube along its middle, as far as it was followed. It may go on beyond that.", notNegative},
	"appendixWallMm":          {"mm", "Thickness of its wall, only where the scan can resolve it.", notNegative},
	"appendixFatHu":           {"HU", "Mean density of the fat around the tube.", signed},
	"appendixFatDifferenceHu": {"HU", "Fat around the tube less fat elsewhere in the same scan.", signed},
	"appendixDenseLongestMm":  {"mm", "Longest diameter of a dense object inside the tube.", notNegative},
	"appendixDenseHu":         {"HU", "Mean density of a dense object inside the tube.", signed},

	"enthesisPlacesToReview":       {"", "Number of dense places at the attachments of tendons suggested for review.", notNegative},
	"enthesisLongestMm":            {"mm", "Longest diameter of a dense focus at an attachment.", notNegative},
	"enthesisVolumeMm3":            {"mm3", "Volume of a dense focus at an attachment.", notNegative},
	"enthesisMeanHu":               {"HU", "Mean density of a dense focus at an attachment.", signed},
	"enthesisToBoneMm":             {"mm", "Smallest distance between a dense focus and the bone.", notNegative},
	"iliopsoasAreaCm2":             {"cm2", "Cross-section of the iliopsoas muscle at the level the section names.", notNegative},
	"iliopsoasMeanHu":              {"HU", "Mean density of the iliopsoas muscle at that level.", signed},
	"iliopsoasAreaDifferenceCm2":   {"cm2", "Cross-section of the left less the right iliopsoas muscle.", signed},
	"iliopsoasDensityDifferenceHu": {"HU", "Density of the left less the right iliopsoas muscle.", signed},

	"ageYears":              {"years", "Age at the study, from the year of birth. Before the birthday the patient is one year younger.", notNegative},
	"bodyMassIndex":         {"kg/m2", "Weight over the square of the height, both stated.", notNegative},
	"bodySurfaceAreaM2":     {"m2", "Surface of the body, estimated from the stated height and weight by the formula of Mosteller.", notNegative},
	"organVolumeIndex":      {"ml/m2", "Volume of an organ over the body surface area.", notNegative},
	"aortaSurfaceIndex":     {"mm/m2", "Largest diameter of the aorta over the body surface area.", notNegative},
	"aortaHeightIndex":      {"mm/m", "Largest diameter of the aorta over the height.", notNegative},
	"muscleIndex":           {dicomUnitAreaIndex, "Area of the muscles in the slice over the square of the height.", notNegative},
	"subcutaneousFatIndex":  {dicomUnitAreaIndex, "Area of the subcutaneous fat over the square of the height.", notNegative},
	"visceralFatIndex":      {dicomUnitAreaIndex, "Area of the visceral fat over the square of the height.", notNegative},
	"intermuscularFatIndex": {dicomUnitAreaIndex, "Area of the fat between and in the muscles over the square of the height.", notNegative},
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
	kind := dicomReportCatalog[name]
	return dicomReportMeasure{Name: name, Value: value, Unit: kind.unit, Signed: kind.signed, Uncertainty: u}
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

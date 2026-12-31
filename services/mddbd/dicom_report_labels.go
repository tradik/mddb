package main

import (
	"cmp"
	"fmt"
	"strings"

	"mddb/internal/aorta"
	"mddb/internal/spine"
	"mddb/internal/stats"
)

// The words for the measurements of a report. Its text has these in place of the
// names of fields; dicom_report_glossary.go has the words for other codes.

var dicomReportLabels = map[string]string{
	"vertebraeMeasured": "vertebral bodies measured", "levelsToReview": "measurements to review",
	"vertebraHeightFrontMm": "height in front", "vertebraHeightMiddleMm": "height in the middle", "vertebraHeightBackMm": "height at the back",
	"vertebraDensityHu": "density inside", "canalDepthMm": "depth of the canal",
	"rimUpperMm": "bone beyond the upper edge", "rimLowerMm": "bone beyond the lower edge",
	"discHeightFrontMm": "disc space in front", "discHeightMiddleMm": "disc space in the middle", "discHeightBackMm": "disc space at the back",
	"discGasMl": "gas in the disc space", "discCalciumMl": "calcium in the disc space",
	"offsetForwardMm": "offset to the front", "offsetSidewaysMm": "offset to the left",
	"curveSagittalDegrees": "angle seen from the side", "curveCoronalDegrees": "angle seen from the front",

	"aortaMaxMm": "largest diameter of the aorta", "aortaLengthMm": "length", "aortaTortuosity": "length over straight distance",
	"aortaCalciumMm3": "volume of calcium in the wall", "aortaCalciumScore": "calcium score", "aortaPartMaxMm": "largest diameter of the part",
	"aortaPartEquivalentMm": "diameter of a circle of the same area", "aortaPartCalciumMm3": "volume of calcium in the part", "iliacMaxMm": "largest diameter of the artery",

	"bodyAreaCm2": "area of the trunk", "circumferenceMm": "circumference of the trunk", "anteroposteriorMm": "depth of the trunk",
	"transverseMm": "width of the trunk", "subcutaneousFatCm2": "area of fat under the skin", "visceralFatCm2": "area of fat inside the abdomen",
	"visceralToSubcutaneous": "fat inside the abdomen over fat under the skin", "intermuscularFatCm2": "area of fat between the muscles",
	"muscleCm2": "area of the muscles", "muscleMeanHu": "density of the muscles", "trunkVolumeMl": "volume of the trunk",
	"wallPlacesToReview": "places of the wall to review", "wallUnclearPlaces": "places where the wall cannot be followed", "wallAssessedShare": "part of the wall that was looked at",
	"midlineWidestMm": "largest distance between the rectus muscles", "midlineMedianMm": "usual distance between the rectus muscles",
	"groinLeftCalibreMm": "thickest structure in the left groin", "groinRightCalibreMm": "thickest structure in the right groin", "groinAsymmetryMl": "left groin less right groin",
	"openingWidthMm": "width of the opening", "openingLengthMm": "length of the opening", "openingAreaCm2": "area of the opening",
	"protrusionMl": "volume beyond the wall", "protrusionHeightMm": "height beyond the wall", "protrusionWidthMm": "width beyond the wall", "protrusionLengthMm": "length beyond the wall",
	"openingToProtrusion": "width of the opening over the width beyond it", "groinCalibreMm": "thickest structure in the groin", "groinExcessMl": "volume above that of the other groin",
	"hiatusAboveMm": "height above the diaphragm", "hiatusWidthMm": "width of the opening of the diaphragm",
	"separationWidthMm": "largest distance between the rectus muscles in this part", "separationLengthMm": "height over which the rectus muscles are apart",

	"bowelTracedShare": "part of the bowel that was followed", "bowelPlacesToReview": "places of the bowel to review", "bowelGasMl": "gas in the bowel",
	"bowelFluidMl": "fluid below gas", "bowelDenseMl": "stool and contrast agent", "gasOutsideBowelMl": "gas that may lie outside bowel", "gasFluidLevels": "gas-fluid levels",
	"bowelOutpouchings": "outpouchings", "bowelCalibreMm": "widest calibre", "bowelCalibreRatio": "wide over narrow side", "bowelWiderSideMm": "calibre of the wide side",
	"bowelNarrowerSideMm": "calibre of the narrow side", "bowelCount": "number", "bowelWidestLevelMm": "width of the widest level", "bowelGasPocketMl": "volume of the gas",
	"bowelLargestMm": "largest extent", "bowelWallMm": "thickness of the wall", "bowelFatHu": "density of the fat around", "bowelFatElsewhereHu": "density of the fat elsewhere",
	"bowelFatRiseHu": "difference of the two densities",

	"vesselPlacesToReview": "places of the vessels to review", "vesselSmallestMm": "smallest diameter the scan supports", "vesselDensityHu": "density of the blood",
	"vesselCalciumMm3": "volume of calcium in the walls", "vesselFollowedMm": "length that was followed", "vesselOriginMm": "diameter behind the origin",
	"vesselTypicalMm": "usual diameter", "vesselNarrowestPercent": "diameter at the narrowest place below that before and behind", "vesselCalibreMm": "diameter",

	"appendixDiameterMm": "largest outer diameter", "appendixLengthMm": "length of the tube that was followed", "appendixWallMm": "thickness of the wall of the tube",
	"appendixFatHu": "density of the fat around the tube", "appendixFatDifferenceHu": "fat around less fat elsewhere",
	"appendixDenseLongestMm": "longest diameter of the dense object", "appendixDenseHu": "density of the dense object",

	"enthesisPlacesToReview": "places at the attachments of tendons to review", "enthesisLongestMm": "longest diameter of the dense focus", "enthesisVolumeMm3": "volume of the dense focus",
	"enthesisMeanHu": "density of the dense focus", "enthesisToBoneMm": "distance to the bone", "iliopsoasAreaCm2": "area of the iliopsoas muscle",
	"iliopsoasMeanHu": "density of the iliopsoas muscle", "iliopsoasAreaDifferenceCm2": "area of the iliopsoas, left less right",
	"iliopsoasDensityDifferenceHu": "density of the iliopsoas, left less right",

	"ageYears": "age", "bodyMassIndex": "body mass index", "bodySurfaceAreaM2": "body surface area",
	"organVolumeIndex": "volume over body surface area", "aortaSurfaceIndex": "diameter of the aorta over body surface area",
	"aortaHeightIndex": "diameter of the aorta over height", "muscleIndex": "area of the muscles over the square of the height",
	"subcutaneousFatIndex": "fat under the skin over the square of the height", "visceralFatIndex": "fat inside the abdomen over the square of the height",
	"intermuscularFatIndex": "fat between the muscles over the square of the height",
	"subcutaneousFatMl":     "volume of fat under the skin", "visceralFatMl": "volume of fat inside the abdomen",

	"sliceCount": "number of slices", "sliceSpacingMm": "distance between slices", "sliceThicknessMm": "thickness of a slice",
	"pixelRowsMm": "distance between rows of pixels", "pixelColumnsMm": "distance between columns of pixels", "tubeVoltageKv": "tube voltage",
	"noiseSdHu": "noise of the scan", "voxels": "voxels measured", "volumeMl": "volume", "volumeMm3": "volume of the focus", "volume": "volume",
	"meanHu": "mean density", "sdHu": "standard deviation of the density", "medianHu": "median density", "robustSdHu": "robust standard deviation of the density",
	"iqrHu": "interquartile range of the density", "p5Hu": "5th percentile of the density", "p25Hu": "25th percentile of the density",
	"p75Hu": "75th percentile of the density", "p95Hu": "95th percentile of the density", "minHu": "lowest density", "maxHu": "highest density",
	"cv": "coefficient of variation", "skewness": "skewness of the density",
	"extentColumnsMm": "extent from side to side", "extentRowsMm": "extent from front to back", "extentSlicesMm": "extent across the slices",
	"surfaceMm2": "area of the surface", "sphericity": "sphericity", "maxDiameterMm": "longest diameter", "coreHu": "density of the dense part",
	"differenceHu": "difference from the organ", "zRobust": "difference from the median of the organ in robust standard deviations",
	"zClassic": "difference from the mean of the organ in standard deviations", "zOfArea": "difference of averages over 6 mm in robust standard deviations",
	"surroundMeanHu": "mean density of the tissue next to it", "cnr": "contrast-to-noise ratio", "noveltyScore": "how unlike the compared cubes it is",
	"liverTissueMeanHu": "mean density of the liver tissue", "spleenMeanHu": "mean density of the spleen", "liverMinusSpleenHu": "liver less spleen",
	"pancreasBodyThicknessMm": "thickness of the body of the pancreas", "pancreasTailThicknessMm": "thickness of the tail of the pancreas",
	"pancreasMinusSpleenHu": "pancreas less spleen",
	"liverToSpleenRatio":    "liver over spleen", "partSpreadHu": "largest difference between the parts of the liver",
	"stoneLargestDiameterMm": "largest diameter of the possible stone", "stoneVolumeMm3": "volume of the possible stone",
	"stoneEllipsoidVolumeMm3": "volume as an ellipsoid", "stoneMeanHu": "mean density of the possible stone", "stoneCoreHu": "density of its core",
	"stoneMaxHu": "highest density of the possible stone", "skinDistanceMm": "distance to the skin", "skinDistanceSpreadMm": "difference of the three distances to the skin",
	"displacementMm": "distance from the place at the date before", "placePeakHu": "highest density at its place", "placeDifferenceHu": "that density less the tissue around the place",
	"placeZRobust": "the same difference in robust standard deviations", "placeCnr": "the same difference over the noise", "placeRadiusMm": "radius searched around the place",
	"volumeDifferenceMl": "difference of the volumes", "volumeRatio": "left volume over right volume", "meanDifferenceHu": "difference of the mean densities",
}

// dicomMarkLabels are the words for what a mark was measured by.
var dicomMarkLabels = map[string]string{
	spine.MeasureBodyHeight: "height of the vertebral body", spine.MeasureWedge: "height in front over height at the back",
	spine.MeasureBiconcavity: "height in the middle over height at the edges", spine.MeasureTrabecular: "density inside", spine.MeasureCanal: "depth of the canal",
	spine.MeasureUpperRim: "bone beyond the upper edge", spine.MeasureLowerRim: "bone beyond the lower edge", spine.MeasureDiscHeight: "height of the disc space",
	spine.MeasureGas: "gas in the disc space", spine.MeasureCalcium: "calcium in the disc space", spine.MeasureSagittal: "offset to the front",
	spine.MeasureCoronal: "offset to the left", spine.MeasureEndplateLost: "part of the endplates that shows",

	aorta.MeasureDiameter: "largest diameter", aorta.MeasureRatio: "diameter over that of the vessel beside it", aorta.MeasureLayer: "thickness of the layer",
	aorta.MeasureChannel: "area of the second channel", aorta.MeasureDense: "density of the wall above that of the blood", aorta.MeasureGas: "area of the gas",
	aorta.MeasureCalcium: "part of the circumference with calcium", aorta.MeasureUnclear: "length without a clear edge",
}

var dicomZoneLabels = map[aorta.Zone]string{
	aorta.ZoneArch: "ascending aorta and arch", aorta.ZoneThoracic: "thoracic aorta", aorta.ZoneAboveRenal: "abdominal aorta above the renal arteries",
	aorta.ZoneBelowRenal: "abdominal aorta below the renal arteries", aorta.ZoneAbdominal: "abdominal aorta", aorta.ZoneUnknown: "part that has no name",
}

// dicomZoneParts are the same parts as places in the aorta.
var dicomZoneParts = map[aorta.Zone]string{
	aorta.ZoneArch: "ascending part and arch", aorta.ZoneThoracic: "thoracic part", aorta.ZoneAboveRenal: "abdominal part above the renal arteries",
	aorta.ZoneBelowRenal: "abdominal part below the renal arteries", aorta.ZoneAbdominal: "abdominal part", aorta.ZoneUnknown: "part that has no name",
}

// labelled is the word for a name, the name itself for one without.
func labelled(words map[string]string, name string) string { return cmp.Or(words[name], name) }

// joinWords puts the texts there are together.
func joinWords(texts ...string) string {
	var there []string
	for _, text := range texts {
		if text != "" {
			there = append(there, text)
		}
	}
	return strings.Join(there, ", ")
}

// plainAmount is a number with its unit and error, without the sources of the
// error, which the JSON form has.
func plainAmount(value float64, unit string, u *stats.Uncertainty) string {
	if unit == "ratio" {
		unit = ""
	}
	return amount(value, strings.TrimSpace(unit), withoutBasis(u))
}

func withoutBasis(u *stats.Uncertainty) *stats.Uncertainty {
	if u == nil {
		return nil
	}
	return &stats.Uncertainty{PlusMinus: u.PlusMinus, Interval: u.Interval}
}

// marks say in words what reached a limit.
func (m *dicomMark) words(u *stats.Uncertainty, place ...string) string {
	text := fmt.Sprintf("%s: %s %s: %s, limit %s", joinWords(place...), sentence(m.Reason), sentenceStart(labelled(dicomMarkLabels, m.Measurement)),
		plainAmount(m.Value, m.Unit, u), dicomNumber(m.Threshold))
	if m.Comparison != nil {
		text += ", compared with " + dicomNumber(*m.Comparison)
	}
	return text + "."
}

// sentence ends a text with one full stop.
func sentence(text string) string { return strings.TrimRight(text, ".") + "." }

func sentenceStart(text string) string {
	if text == "" {
		return ""
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

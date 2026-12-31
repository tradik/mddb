package main

import "reflect"

// The output schema of dicom_review, and the parts it shares.

func outDicomIndices() map[string]interface{} { return outObject(outIntegers("start", "end")) }

// outError is an uncertainty.
func outError() map[string]interface{} {
	return outObject(outAll(outNumbers("plusMinus"), outTexts("bias"), outProps{
		"basis": outArray(outObject(outAll(outTexts("source"), outNumbers("plusMinus")))), "interval": outObject(outNumbers("low", "high")),
	}))
}

// outErrors are those of the named values.
func outErrors(names ...string) outProps {
	of := outProps{}
	for _, name := range names {
		of[name] = outError()
	}
	return outProps{"uncertainty": outObject(of)}
}

// outBeyond says which of the named changes exceed their error.
func outBeyond(names ...string) outProps {
	of := outProps{}
	for _, name := range names {
		of[name] = outType("boolean")
	}
	return outProps{"beyondMeasurementError": outObject(of)}
}

func outDensity() map[string]interface{} {
	return outObject(outAll(outIntegers("voxels", "blocks"), outNumbers("mean", "sd", "median", "robustSd", "min", "max", "iqr", "cv", "skewness"),
		outProps{"percentiles": outObject(outNumbers("p1", "p5", "p25", "p50", "p75", "p95", "p99")), "meanCi95": outObject(outNumbers("low", "high"))}))
}

// without leaves properties out of the schema of an object: those the tool never
// fills in at that place.
func without(object map[string]interface{}, names ...string) map[string]interface{} {
	props, _ := object["properties"].(outProps)
	for _, name := range names {
		delete(props, name)
	}
	return object
}

func outDeviation() map[string]interface{} {
	return outObject(outNumbers("zRobust", "zClassic", "surroundMeanHu", "cnr"))
}

func outFalseMarks() map[string]interface{} {
	return outObject(outAll(outNumbers("rate", "upper95"), outIntegers("trials"), outTexts("basis")))
}

// outFocusPlace is what a date shows at the place of a focus.
func outFocusPlace() map[string]interface{} {
	place := outProps{"centre": outObject(outIntegers("slice", "row", "column")), "centreMm": outArray(outType("number"))}
	return outObject(outAll(place, outErrors("centreMm", "peakHu"), outTexts("fromDate"), outNumbers("radiusMm", "peakHu", "differenceHu"), outProps{
		"spheres": outArray(outObject(outAll(outErrors("meanHu"), outIntegers("voxels"), outNumbers("radiusMm", "maxHu", "meanHu")))),
		"tissue":  without(outDensity(), "blocks", "meanCi95"), "deviationFromTissue": outDeviation(), "deviationFromOrgan": without(outDeviation(), "surroundMeanHu", "cnr"),
		"brightest": outObject(outAll(place, outErrors("maxDiameterMm", "offsetMm"), outIntegers("voxels"),
			outNumbers("volumeMm3", "maxDiameterMm", "offsetMm"))),
		"expectedFalseMarkRate": outFalseMarks(),
	}))
}

// outMaskFocus is what a mask says about the dense focus it holds.
func outMaskFocus() map[string]interface{} {
	return outObject(outAll(outTexts("parentMask", "suggestion"), outNumbers("maxDiameterMm", "maxHu", "coreHu", "confidence"),
		outProps{"centreMm": outArray(outType("number")), "position": outObject(outTexts("region", "third"))}))
}

// outDicomNovelty is the part of a review that compares by vectors.
func outDicomNovelty(placed outProps) map[string]interface{} {
	texts, numbers := outArray(outType("string")), outArray(outType("number"))
	match := outArray(outObject(outAll(outTexts("set", "collection", "seriesKey", "maskKey", "studyDate"), outNumbers("distance"),
		outProps{"centre": outObject(outIntegers("slice", "row", "column")), "centreMm": numbers})))
	return outObject(outAll(outIntegers("descriptorVersion", "cubes", "regionsTotal"), outNumbers("cubeMm", "stepMm", "minZ"), outProps{
		"space": outObject(outAll(outTexts("source", "model", "modelVersion"), outIntegers("dimension"))),
		"sets": outArray(outObject(outAll(outTexts("name", "reason"), outIntegers("referenceSize"),
			outProps{"insufficientReference": outType("boolean"), "masks": texts,
				"structureDistances":    outArray(outObject(outAll(outTexts("maskKey"), outNumbers("distance")))),
				"demographics":          outObject(outAll(outTexts("filter", "reason"), outIntegers("leftOut", "unknown"))),
				"expectedFalseMarkRate": outFalseMarks()}))),
		"regions": outArray(outObject(outAll(placed, outNumbers("volumeMl", "score"), outProps{"flaggedBy": texts, "evidence": match,
			"percentiles": outArray(outObject(outAll(outTexts("set"), outNumbers("percentile"), outIntegers("of")))),
			"density":     outDensity(), "deviation": outDeviation()}))),
		"grid": outObject(outAll(outNumbers("stepMm"), outIntegers("scoreSteps"),
			outProps{"originMm": numbers, "dimensions": outArray(outType("integer"))})), // the tool leaves scores out
		"similar": match,
	}))
}

func outDicomReview() map[string]interface{} {
	texts, numbers, indices := outArray(outType("string")), outArray(outType("number")), outDicomIndices()
	placed := outProps{
		"centre": outObject(outIntegers("slice", "row", "column")), "centreMm": numbers, "referenceMm": numbers,
		"bounds": outObject(outProps{"slices": indices, "rows": indices, "columns": indices}),
	}
	measured := outAll(outTexts("densityBand", "suggestion"), outIntegers("voxels"),
		outNumbers("maxDiameterMm", "volumeMm3", "maxHu", "meanHu", "coreHu", "confidence"),
		outProps{"sizeMm": numbers, "position": outObject(outTexts("region", "third")), "reasons": texts,
			"uncertainty": outObject(outProps{"sizeMm": outArray(outError()), "maxDiameterMm": outError(), "volumeMm3": outError(), "coreHu": outError()}),
			"density":     outDensity(), "deviation": outDeviation()})
	stone := outProps{"stoneFacts": outShort("Size, density, distance to the skin and position with their ranges, planningFactors beside marks, " +
		"outcomeEstimates of published models with the rate, its range, the study group and the citation, and the statement to give with them")}
	focus := outObject(outAll(placed, measured, stone, outTexts("maskKey", "stoneFactsReason")))
	// In the history a focus has its place in its own scan only.
	own := outAll(placed, measured)
	delete(own, "referenceMm")
	changed := []string{"maxDiameterDifferenceMm", "volumeDifferenceMm3", "coreDifferenceHu"}
	seen := outObject(outAll(outTexts("studyDate", "seriesKey", "maskKey", "state", "classification", "reason"), outNumbers("displacementMm"),
		outErrors("displacementMm"), outBeyond("displacementMm"), outProps{"focus": outObject(own), "place": outFocusPlace(),
			"change": outObject(outAll(outTexts("fromDate"), outNumbers(changed...), outErrors(changed...), outBeyond(changed...)))}))
	difference := []string{"volumeDifferenceMl", "volumePercent", "meanDifferenceHu"}
	return outObject(outAll(outTexts("collection", "key", "studyDate", "organ", "contrastReason", "disclaimer"),
		outNumbers("filledVolumeMl"), outIntegers("candidatesTotal"), outProps{
			"mask":    outObject(outAll(outTexts("key", "label", "method", "reviewStatus"), outIntegers("voxelCount"), outNumbers("volumeMm3"))),
			"density": outDensity(), "noise": outObject(outAll(outNumbers("sdHu"), outIntegers("blocks"))),
			"shape":        outObject(outAll(outNumbers("surfaceMm2", "sphericity"), outErrors("extentMm", "surfaceMm2", "sphericity"), outProps{"extentMm": numbers})),
			"registration": outRegistration(),
			"candidates": outArray(outObject(outAll(placed, outTexts("direction"),
				outNumbers("volumeMl", "meanHu", "differenceHu", "z"), outErrors("volumeMl", "meanHu"),
				outProps{"density": outDensity(), "deviation": outDeviation()}))),
			"contrastLimitsDenseFoci": outType("boolean"),
			"denseFoci":               outArray(focus),
			"focusHistory": outArray(outObject(outProps{"centreMm": numbers, "dates": outArray(seen),
				"history": outShort("Changes of size, volume, density and place between the dates, each with its error")})),
			"dates": outArray(outObject(outAll(outTexts("studyDate", "seriesKey", "maskKey"), outNumbers("volumeMl", "meanHu"),
				outErrors("volumeMl", "meanHu"), outProps{"current": outType("boolean")}))),
			"changes": outArray(outObject(outAll(outTexts("fromDate", "toDate", "fromMaskKey", "toMaskKey"),
				outNumbers(difference...), outErrors(difference...), outBeyond(difference...),
				outProps{"flagged": texts, "limits": texts, "withinMeasurementError": texts}))),
			"liverDensity":    outLiverDensity(),
			"pancreasDensity": mcpSchemaOf(reflect.TypeFor[dicomPancreasDensity]()),
			"references":      outReferences(),
			"novelty":         outDicomNovelty(placed),
			"rules": outObject(outAll(outNumbers("minZ", "minVolumeMl", "minVolumeChangePercent", "minMeanChangeHu", "denseMinHu",
				"raisedMinZ", "raisedMinDifferenceHu", "measurementErrorFactor"),
				outIntegers("denseMinVoxels"))),
			"caveats": texts,
		}, outErrors("volumeMm3", "meanHu")))
}

// outLiverDensity is the part of a review about the density of the liver.
func outLiverDensity() map[string]interface{} {
	texts := outArray(outType("string"))
	tissue := outNumbers("meanHu", "medianHu", "volumeMl")
	values := outAll(tissue, outTexts("contrast", "contrastReason"), outNumbers("liverMinusSpleenHu", "liverToSpleenRatio", "kvp"), outProps{
		"spleen": outObject(outAll(tissue, outTexts("maskKey"), outErrors("meanHu"))), "contrastLimitsDensity": outType("boolean"),
	}, outErrors("meanHu", "liverMinusSpleenHu", "liverToSpleenRatio"))
	difference := []string{"meanDifferenceHu", "liverMinusSpleenDifferenceHu"}
	return outObject(outAll(values, outNumbers("partSpreadHu"), outProps{
		"parts":       outArray(outObject(outAll(tissue, outTexts("name"), outProps{"uncertainty": outError()}))),
		"suggestions": outArray(outObject(outAll(outTexts("suggestion", "part"), outProps{"reasons": texts, "beyondMeasurementError": outType("boolean")}))),
		"dates":       outArray(outObject(outAll(values, outTexts("studyDate", "seriesKey", "maskKey"), outProps{"current": outType("boolean")}))),
		"changes": outArray(outObject(outAll(outTexts("fromDate", "toDate"), outNumbers(difference...), outErrors(difference...), outBeyond(difference...),
			outProps{"kvpDiffers": outType("boolean"), "limits": texts}))),
		"rules": outObject(outNumbers("liverMinMeanHu", "liverMaxBelowSpleenHu", "liverMinPartDifferenceHu")),
	}))
}

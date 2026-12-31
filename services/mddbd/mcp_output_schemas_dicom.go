package main

import "mddb/internal/imgcompare"

// Output schemas of the imaging tools that answer with data. The Go types are
// dicomTimelineResponse, dicomMeasureResponse, dicomMaskAnswer and imgcompare.Result;
// TestDicomSchemasMatchTheAnswerTypes keeps names and nesting in step.

type outProps = map[string]interface{}

// outTexts, outNumbers and outIntegers declare several properties at once.
func outTexts(names ...string) outProps    { return outSame("string", names) }
func outNumbers(names ...string) outProps  { return outSame("number", names) }
func outIntegers(names ...string) outProps { return outSame("integer", names) }

func outSame(typeName string, names []string) outProps {
	props := outProps{}
	for _, n := range names {
		props[n] = outType(typeName)
	}
	return props
}

// outEnum declares a text that has one of the given values.
func outEnum(values ...string) outProps { return outProps{"type": "string", "enum": values} }

// outAll merges property groups.
func outAll(groups ...outProps) outProps {
	props := outProps{}
	for _, g := range groups {
		props = outWith(props, g)
	}
	return props
}

func outDicomTimeline() map[string]interface{} {
	numbers := outArray(outType("number"))
	finding := outAll(outTexts("key", "source", "reviewStatus", "text"), outIntegers("sliceIndex"))
	mask := outAll(outTexts("key", "label", "method", "reviewStatus", "organ", "located", "source", "segmentedAt", "structure", "currentSince"), outIntegers("voxelCount"),
		outNumbers("volumeMm3", "meanHu", "confidence"), outIntegers("huMin", "huMax", "openingRadius"),
		outProps{"stale": outType("boolean"), "incomplete": outType("boolean"), "sizeMm": outArray(outType("number")), "focus": outMaskFocus(),
			"model": outSegmenterModel(), "current": outType("boolean")},
		outErrors("volumeMm3", "meanHu", "maxDiameterMm"))
	indexes := outArray(outType("integer"))
	description := outAll(outTexts("key", "text", "model", "language", "orientation", "reviewStatus", "disclaimer"), outIntegers("createdAt"),
		outProps{"sliceIndexes": indexes, "window": outObject(outNumbers("center", "width")), "stale": outType("boolean")})
	series := outAll(
		outTexts("key", "seriesInstanceUid", "modality", "bodyPart", "description", "frameOfReferenceUid", "kernel",
			"contrast", "burnedIn", "recognizable", "importState"),
		outIntegers("sliceCount"),
		outNumbers("sliceThickness", "coverageMm", "kvp"),
		outProps{
			"pixelSpacing": numbers, "orientation": numbers,
			"calibrated": outType("boolean"), "hasPixels": outType("boolean"),
			"geometryIssues": outArray(outType("string")),
			"findings":       outArray(outObject(finding)),
			"masks":          outArray(outObject(mask)),
			"descriptions":   outArray(outObject(description)),
		})
	study := outAll(outTexts("key", "studyInstanceUid", "studyDate", "modality", "bodyPart", "description", "patientSex", "patientAgeBand"),
		outNumbers("patientWeightKg", "patientHeightM"),
		outProps{"series": outArray(outObject(series))})
	return outObject(outAll(outTexts("collection", "subjectId"), outIntegers("total"),
		outProps{"truncated": outType("boolean"), "studies": outArray(outObject(study))}))
}

func outDicomMeasure() map[string]interface{} {
	indices := outObject(outIntegers("start", "end"))
	histogram := outAll(outNumbers("low", "high", "binWidth"), outProps{"counts": outArray(outType("integer"))})
	statistics := outAll(outNumbers("min", "max", "mean", "stdDev"), outProps{
		"histogram":   outObject(histogram),
		"percentiles": outObject(outNumbers("p1", "p5", "p25", "p50", "p75", "p95", "p99")),
	})
	interval := outAll(outNumbers("min", "max", "fraction", "volumeMm3"), outIntegers("voxels"))
	mask := outAll(outTexts("key", "label", "method", "reviewStatus"), outIntegers("voxelCount"), outNumbers("volumeMm3"))
	return outObject(outAll(outTexts("key", "studyDate", "modality", "unit"), outIntegers("voxels", "padding"),
		outNumbers("voxelVolumeMm3"), outProps{
			"calibrated":     outType("boolean"),
			"slices":         indices,
			"box":            outObject(outProps{"rows": indices, "columns": indices}),
			"mask":           outObject(mask),
			"statistics":     outObject(statistics),
			"intervals":      outArray(outObject(interval)),
			"geometryIssues": outArray(outType("string")),
		}))
}

func outDicomSegment() map[string]interface{} {
	indices := outObject(outIntegers("start", "end"))
	report := outAll(outIntegers("min", "max", "voxels", "surfaceVoxels", "borderVoxels", "removedComponents", "removedVoxels"),
		outNumbers("borderFraction"),
		outSame("boolean", []string{"limitReached", "workLimitReached", "removedLimited", "paddingExcluded"}))
	return outObject(outAll(outTexts("collection", "key", "seriesKey", "studyDate", "label", "method", "reviewStatus", "organ", "located", "source", "structure"),
		outIntegers("voxelCount", "minHu", "maxHu"), outNumbers("volumeMm3", "meanHu", "sdHu", "confidence"), outProps{
			"model": outSegmenterModel(), "fallback": outObject(outTexts("reason", "message")),
			"incomplete": outType("boolean"),
			"sizeMm":     outArray(outType("number")),
			"focus":      outMaskFocus(),
			"seeds":      outArray(outObject(outIntegers("slice", "row", "column"))),
			"checks":     outArray(outObject(outAll(outTexts("name", "statement"), outProps{"passed": outType("boolean")}))),
			"bounds":     outObject(outProps{"slices": indices, "rows": indices, "columns": indices}),
			"report":     outObject(report),
			"caveats":    outArray(outType("string")),
		}, outErrors("volumeMm3", "meanHu", "maxDiameterMm")))
}

// outRegistration says how one mask was laid on another, outOutline where they
// differ.
func outRegistration() map[string]interface{} {
	return outObject(outAll(outTexts("status"), outNumbers("meanMm", "p95Mm", "rotationDegrees"),
		outProps{"translationMm": outArray(outType("number"))}))
}

func outOutline() map[string]interface{} {
	place := outObject(outAll(outNumbers("volumeMl", "maxMm"), outProps{"centreMm": outArray(outType("number"))}))
	change := outObject(outAll(outNumbers("volumeMl", "maxMm"), outProps{"places": outArray(place)}))
	return outObject(outAll(outNumbers("dice"), outProps{"grown": change, "shrunk": change}))
}

func outDicomCompare() map[string]interface{} {
	texts := outArray(outType("string"))
	point := outTexts("studyDate", "seriesKey")
	rule := outProps{
		"band": outObject(outAll(outIntegers("points"), outProps{"floorApplied": outType("boolean")},
			outNumbers("median", "mad", "low", "high", "z", "maxZ"))),
		"threshold": outObject(outNumbers("changePercent", "limitPercent")),
	}
	change := outObject(outAll(point, outNumbers("value", "difference", "percent"),
		outProps{"uncertainty": outError(), "beyondMeasurementError": outType("boolean")}))
	reasons := outArray(outObject(outTexts("code", "statement")))
	check := outAll(outTexts("code", "outcome", "reference", "value", "unit", "statement"), outNumbers("difference", "limit"))
	measure := outAll(outTexts("measure", "basis", "statement"), outNumbers("value"), rule, outProps{
		"kind":     outEnum(imgcompare.KindFraction, imgcompare.KindVolume, imgcompare.KindScalar),
		"interval": outObject(outNumbers("min", "max")), "previous": change, "fromBaseline": change,
		"reviewCandidate": outType("boolean"), "suppressedBy": texts, "uncertainty": outError(), "withinMeasurementError": outType("boolean"),
	})
	summary := outAll(outTexts("statement"), outIntegers("points", "comparable", "flagSuppressed"), outProps{
		"leftOut":        outArray(outObject(outAll(point, outProps{"reasons": reasons}))),
		"valuesCompared": outType("boolean"),
		"baseline":       outObject(point),
		"candidates":     outArray(outObject(outAll(point, rule, outTexts("measure", "basis", "statement"), outNumbers("value")))),
		"notMeasured":    texts,
		"rules":          outObject(outAll(outNumbers("minChangePercent", "maxZ", "madFloorPercent"), outIntegers("minHistory"))),
		"caveats":        texts,
	})
	return outObject(outProps{
		"summary": outObject(summary),
		"points": outArray(outObject(outAll(point, outTexts("status", "statement"), outProps{
			"baseline": outType("boolean"), "comparability": outArray(outObject(check)), "checksPassed": texts,
			"measures": outArray(outObject(measure)), "registration": outRegistration(), "outline": outOutline(),
			"focus": outObject(outAll(outNumbers("maxDiameterMm", "maxHu", "coreHu", "displacementMm"),
				outProps{"sizeMm": outArray(outType("number")), "centreMm": outArray(outType("number"))},
				outErrors("maxDiameterMm", "displacementMm"), outBeyond("displacementMm"))),
		}))),
	})
}

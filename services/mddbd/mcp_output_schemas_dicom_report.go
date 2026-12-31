package main

import "reflect"

// The output schema of dicom_report.

func outReportMeasures() map[string]interface{} {
	return outArray(outObject(outAll(outTexts("name", "at", "unit"), outNumbers("value"), outProps{
		"signed": outType("boolean"), "uncertainty": outError(), "ci95": outObject(outNumbers("low", "high")), "comparedWith": outObject(outAll(outTexts("name"), outNumbers("value"))),
	})))
}

func outReportSection() map[string]interface{} {
	return outObject(outProps{"measures": outReportMeasures(), "references": outReferences(), "overTime": outReportTime(), "notes": outArray(outType("string")),
		"decisions": outArray(outObject(outTexts("place", "status", "decidedAt", "decidedBy", "decisionKey")))})
}

func outReportTime() map[string]interface{} {
	texts := outArray(outType("string"))
	value := outObject(outAll(outNumbers("value"), outProps{"uncertainty": outError()}))
	return outObject(outAll(outTexts("trendNote"), outProps{
		"dates": outArray(outObject(outAll(outTexts("studyDate", "when", "classification", "reason", "notMeasured", "seriesKey"), outIntegers("daysBefore"), outProps{
			"measures": outReportMeasures(), "place": outObject(outIntegers("slice", "row", "column")), "expectedFalseMarkRate": outFalseMarks(),
			"limits": texts, "toReview": texts, "notes": texts,
		}))),
		"changes": outArray(outObject(outAll(outTexts("fromDate", "toDate", "from", "to"), outIntegers("days"), outProps{
			"overall": outType("boolean"),
			"differences": outArray(outObject(outAll(outTexts("name", "at", "unit"), outNumbers("before", "after"), outProps{
				"flagged":    outType("boolean"),
				"difference": value, "beyondMeasurementError": outType("boolean"), "percent": value, "perYear": value,
			}))),
			"flagged": texts, "limits": texts,
		}))),
		"trends": outArray(outObject(outAll(outTexts("name", "at", "unit"), outIntegers("points"), outNumbers("slopePerYear", "standardError"),
			outProps{"ci95": outObject(outNumbers("low", "high"))}))),
	}))
}

func outDicomReport() map[string]interface{} {
	texts, measures, overTime := outArray(outType("string")), outReportMeasures(), outReportTime()
	findings := outArray(outObject(outAll(outTexts("id", "organ", "kind", "suggestion", "meaning", "decidedAt", "decidedBy", "decisionKey"), outNumbers("confidence"), outProps{
		"reasons": texts, "measures": measures, "unlikeSets": texts, "overTime": overTime,
		"place": outObject(outAll(outTexts("words"), outProps{
			"centre": outObject(outIntegers("slice", "row", "column")), "centreMm": outArray(outType("number")),
		})),
		"percentiles": outArray(outObject(outAll(outTexts("set"), outNumbers("percentile"), outIntegers("of")))),
	})))
	return outObject(outAll(outIntegers("schemaVersion"), outTexts("generatedAt", "software", "disclaimer"), outProps{
		"deidentified": outType("boolean"),
		"study": outObject(outAll(outTexts("key", "subjectId", "studyDate", "modality", "bodyPart", dicomMetaPatientSex, dicomMetaPatientAgeBand),
			outNumbers(dicomMetaPatientWeight, dicomMetaPatientHeight))),
		"series": outArray(outObject(outAll(outTexts("ref", "key", "kernel", "patientPosition", "contrastStated"),
			outProps{"contrastSeen": outType("boolean"), "measures": measures}))),
		"organs": outArray(outObject(outAll(outTexts("organ", "seriesRef", "maskKey", "method", "source"), outNumbers("confidence"), outProps{
			"model": outSegmenterModel(), "otherOutlines": outArray(outObject(outAll(outTexts("maskKey", "label", "source", "reviewStatus", "currentSince"),
				outProps{"model": outSegmenterModel(), "current": outType("boolean")}))),
			"located": outType("boolean"), "incomplete": outType("boolean"), "measures": measures, "references": outReferences(), "overTime": overTime, "notes": texts,
		}))),
		"notReviewed":     outArray(outObject(outTexts("organ", "reason"))),
		"kidneyAsymmetry": measures,
		"findings":        outObject(outProps{"confirmed": findings, "unconfirmed": findings, "rejected": findings, "seenBeforeOnly": findings}),
		"referenceSets": outArray(outObject(outAll(outTexts("organ", "set", "reason"), outIntegers("referenceSize"), outProps{
			"insufficientReference": outType("boolean"), "demographics": outObject(outAll(outTexts("filter", "reason"), outIntegers("leftOut", "unknown"))),
			"expectedFalseMarkRate": outFalseMarks(),
		}))),
		"hypotheses": outArray(outDicomHypotheses(reflect.TypeFor[dicomReportCalculation]())),
		"entered":    withoutTypedText(outArray(mcpSchemaOf(reflect.TypeFor[dicomReportEntry]()))),
		"patient":    mcpSchemaOf(reflect.TypeFor[dicomReportPatient]()),
		"spine":      outReportSection(),
		"aorta":      outReportSection(),
		"body":       outReportSection(),
		"wall":       without(outReportSection(), "references"),
		"bowel":      without(outReportSection(), "references"),
		"vessels":    without(outReportSection(), "references"),
		"appendix":   without(outReportSection(), "references"),
		"entheses":   without(outReportSection(), "references"),
		"stoneFacts": outArray(outShort("A dense focus of a kidney as a possible stone: finding, measures, planningFactors, outcomeEstimates with citation, " +
			"history and the statement to give with them")),
		"glossary": outArray(outObject(outTexts("term", "meaning"))),
		"limits":   texts,
	}))
}

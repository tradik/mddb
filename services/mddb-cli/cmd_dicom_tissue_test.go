package main

import "testing"

func TestDicomAppendixPrintsItsStatusFirst(t *testing.T) {
	printed(t, `{"appendix":{"status":"uncertain","statement":"A tube that may\u001b be the appendix.","reasons":[{"code":"noContrastAgent","text":"No contrast agent."}],
		"checks":[{"name":"a","passed":true},{"name":"b"}],"otherCandidates":2,"largestDiameterMm":{"value":7,"uncertainty":{"low":6,"high":8.5}},"lengthMm":{"value":60},
		"wall":{"thicknessMm":null,"reason":"noLumenSeen"},"fat":{"differenceHu":{"value":12}},"content":{"gasShare":0.25,"softTissueOrCollapsedShare":0.75},
		"denseContent":[{"kind":"possibleAppendicolith","diametersMm":[{"value":5},{"value":4},{"value":3}],"volumeMm3":{"value":31},"meanHu":{"value":450}}],
		"freeFluid":{"statement":"No fluid was seen near it."},"position":{"name":null,"reason":"it turns"},
		"placesToReview":[{"kind":"possibleAppendicolith","centre":{"voxel":{"slice":1,"row":2,"column":3}},"measurements":{"longestMm":{"value":5}},"reasons":["it is dense"],"confidence":0.6}],
		"notAssessed":["inflammation"],"warnings":["No contrast agent.","w"],"limits":["l"]}}`,
		"A tube that may\uFFFD be the appendix.\nbecause\tNo contrast agent.\nconfidence of the algorithm\t1 of 2 checks passed, no probability\nother tubes like it\t2\n"+
			"largest outer diameter\t7 (6 to 8.5) mm\nlength that was followed\t60 mm\nthickness of the wall\tnot measured: noLumenSeen\nfat around it against fat elsewhere\t12 HU\n"+
			"content\tgas 25 %\tfluid 0 %\tdense 0 %\tsoft tissue or collapsed 75 %\n"+
			"dense object\tpossibleAppendicolith\tlongest diameter 5 mm\tvolume 31 mm³\tmean density 450 HU\nfluid\tNo fluid was seen near it.\nposition\tnot known: it turns\n"+
			"to review\t\tpossibleAppendicolith\tat 1,2,3\n  longestMm\t5\n  it is dense\n  clarity in the pictures 0.6 of 1, no probability\nnot assessed\tinflammation\nwarning: w\nlimit: l\n",
		"appendix", testSeries)
	printed(t, `{"appendix":{"statement":"Found.","lengthMm":{"value":60},"position":{"name":"pelvic"},"denseContent":[{"kind":"denseContent"}]}}`,
		"Found.\nconfidence of the algorithm\t0 of 0 checks passed, no probability\nother tubes like it\t0\nlargest outer diameter\t-\nlength that was followed\t60 mm\n"+
			"thickness of the wall\tnot measured: \nfat around it against fat elsewhere\tnot measured: \ncontent\tgas 0 %\tfluid 0 %\tdense 0 %\tsoft tissue or collapsed 0 %\n"+
			"dense object\tdenseContent\tlongest diameter 0 mm\tvolume -\tmean density -\nfluid\t\nposition\tpelvic\n", "appendix", testSeries)
	printed(t, `{"appendix":{"statement":"The scan allows no answer.","reasons":[{"text":"Thick slices."}]}}`, "The scan allows no answer.\nbecause\tThick slices.\n", "appendix", testSeries)
}

func TestDicomEnthesesPrintWhatWasNotAssessed(t *testing.T) {
	printed(t, `{"entheses":{"status":"partlyAssessed","statement":"Only a part was searched.",
		"foci":[{"kind":"possibleTendonCalcification","site":"greaterTrochanter","side":"right","diametersMm":[{"value":8}],"volumeMm3":{"value":268},"meanHu":{"value":600}}],
		"iliopsoas":{"level":"60 mm above the femoral heads","right":{"areaCm2":{"value":15},"meanHu":{"value":50}},"left":{"reason":"it touches the bowel"},"areaDifferenceCm2":{"value":-3,"beyondMeasurementError":true}},
		"placesToReview":[{"kind":"possibleTendonCalcification","site":"greaterTrochanter","side":"right","centre":{"voxel":{"slice":1,"row":2,"column":3}},"confidence":0.7}],
		"sites":[{"name":"greaterTrochanter","side":"right","assessed":true},{"name":"lesserTrochanter","side":"right","assessed":false,"reason":"outside the scan"}],
		"notAssessed":["tears of tendons"],"warnings":["w"],"limits":["l"]}}`,
		"Only a part was searched.\nright greaterTrochanter\tpossibleTendonCalcification\tlongest diameter 8 mm\tvolume 268 mm³\tmean density 600 HU\niliopsoas muscles\t60 mm above the femoral heads\n"+
			"  right area\t15 cm²\n  right mean density\t50 HU\n  left area\tnot measured: it touches the bowel\n  left mean density\tnot measured: it touches the bowel\n"+
			"  left less right, area\t-3 cm²\tlarger than its error\nto review\tright greaterTrochanter\tpossibleTendonCalcification\tat 1,2,3\n  clarity in the pictures 0.7 of 1, no probability\n"+
			"not assessed\tright lesserTrochanter\toutside the scan\nnot assessed\ttears of tendons\nwarning: w\nlimit: l\n", "entheses", testSeries)
	printed(t, `{"entheses":{"status":"notAssessable","statement":"No pelvis."}}`, "No pelvis.\n", "entheses", testSeries)
}

func TestDicomTissueComparisons(t *testing.T) {
	const dates, first = `{"beforeDate":"2024-01-10","afterDate":"2025-01-09","comparison":`, "from 2024-01-10 to 2025-01-09\n"
	const change = `{"before":{"value":2},"after":{"value":5},"change":3,"beyondMeasurementError":true}`
	printed(t, dates+`{"statusBefore":"found","statusAfter":"uncertain","largestDiameterMm":`+change+`,"wallMm":null,"possibleAppendicoliths":{"before":0,"after":1},"warnings":["w"],"limits":["l"]}}`,
		first+"earlier date\tfound\nlater date\tuncertain\nlargest outer diameter\t2 to 5 mm\tchange 3\tlarger than its error\npossible appendicoliths\t0 to 1\nwarning: w\nlimit: l\n",
		"appendix-compare", testSeries, testLater)
	printed(t, dates+`{"foci":[{"status":"both","site":"iliacCrest","side":"left","longestMm":`+change+`,"volumeMm3":`+change+`},{"status":"notComparable","site":"ischialTuberosity","side":"left"}],
		"iliopsoas":{"rightAreaCm2":`+change+`},"warnings":["w"],"limits":["l"]}}`,
		first+"dense focus\tleft iliacCrest\tat both dates\n  longest diameter\t2 to 5 mm\tchange 3\tlarger than its error\n  volume\t2 to 5 mm³\tchange 3\tlarger than its error\n"+
			"dense focus\tleft ischialTuberosity\tnot compared, as the site was not assessed at the other date\nright iliopsoas, area\t2 to 5 cm²\tchange 3\tlarger than its error\nwarning: w\nlimit: l\n",
		"entheses-compare", testSeries, testLater)
}

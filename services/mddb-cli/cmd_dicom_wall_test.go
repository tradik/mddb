package main

import (
	"strings"
	"testing"
	"time"
)

func printed(t *testing.T, answer string, want string, args ...string) {
	t.Helper()
	out, asked, err := askDicom(t, 200, answer, append(args, "-c", "scans")...)
	if err != nil || out != want {
		t.Errorf("%q %v\nwant %q", out, err, want)
	}
	if route := "POST /v1/dicom/" + strings.Replace(args[0], "-", "/", 1); !strings.HasPrefix(asked, route) {
		t.Errorf("asked %q, want %s", asked, route)
	}
}

func TestDicomWallPrintsItsPlaces(t *testing.T) {
	printed(t, `{"wall":{"assessedShare":0.875,"midline":{"assessable":true,"widest":{"value":20,"unit":"mm","uncertainty":{"plusMinus":3}}},
		"groin":{"assessable":true,"left":{"calibreMm":{"value":12,"unit":"mm"}},"right":{"calibreMm":null,"reason":"nothing found"}},"hiatus":{"assessable":false,"reason":"No vertebrae."},
		"placesToReview":[{"kind":"possibleWallDefect","location":"midline","level":"L4","centre":{"voxel":{"slice":30,"row":20.4,"column":31}},
			"measurements":{"volumeMl":{"value":4,"unit":"ml"},"openingWidthMm":{"value":15,"unit":"mm"}},"reasons":["It is\u001b open."],"confidence":0.6}],
		"unclearPlaces":[{}],"notAssessed":[{"fromClock":2,"toClock":3.5,"fromZMm":10,"toZMm":60,"reason":"Beyond the field."}],"warnings":["w"],"limits":["l"]},
		"masks":[{"place":0,"key":"k"}],"disclaimer":"No diagnosis."}`,
		"looked at\t88 % of the front and side wall\nlargest distance between the rectus muscles\t20 +/- 3 mm\nthickest structure in the left groin\t12 mm\n"+
			"thickest structure in the right groin\tnot measured: nothing found\nheight above the opening of the diaphragm\tnot assessed: No vertebrae.\n"+
			"to review\tmidline L4\tpossibleWallDefect\tat 30,20,31\n  openingWidthMm\t15 mm\n  volumeMl\t4 ml\n  It is\uFFFD open.\n  clarity in the pictures 0.6 of 1, no probability\n"+
			"places where the wall cannot be followed\t1\nnot assessed\t2.0 to 3.5 o'clock seen from the feet\t50 mm of height\tBeyond the field.\nmask\tplace 1\tk\nwarning: w\nlimit: l\nNo diagnosis.\n",
		"wall", testSeries)
}

func TestDicomWallPrintsTheMidline(t *testing.T) {
	printed(t, `{"wall":{"assessedShare":1,"midline":{"assessable":true,"widest":{"value":30,"unit":"mm"},
		"widestLocation":{"slice":7,"level":"L2","fromUmbilicusMm":{"value":45,"uncertainty":{"plusMinus":12},"certain":false},"fromXiphoidMm":{"value":null,"certain":false,"reason":"the lower chest is not in the scan"},"nearCostalMargin":true},
		"aboveReference":[{"lengthMm":{"value":60,"unit":"mm","uncertainty":{"plusMinus":9}},"topLevel":"L1","bottomLevel":"L3","widestMm":30,"beyondMeasurementError":true,"atLeast":true},{"lengthMm":{"value":12,"unit":"mm"},"widestMm":22,"beyondMeasurementError":false}],
		"standardPlaces":[{"place":"aboveUmbilicus","fromUmbilicusMm":30,"widthMm":{"value":24,"unit":"mm"},"certain":false},{"place":"atUmbilicus","widthMm":{"value":21,"unit":"mm"},"certain":true},{"place":"belowUmbilicus","widthMm":null,"reason":"no edge"}]},
		"groin":{"reason":"g"},"hiatus":{"reason":"h"},"options":{"midlineReferenceMm":20}}}`,
		"looked at\t100 % of the front and side wall\nlargest distance between the rectus muscles\t30 mm\n"+
			"  at\tslice 7\tL2\n  above the umbilicus\t45 +/- 12 mm\tdoubtful landmark\n  above the xiphoid process\tnot known: the lower chest is not in the scan\n  near the ribs, where the muscles run apart in everyone\n"+
			"  farther apart than the reference over\t60 +/- 9 mm or more\tL1 to L3\tup to 30 mm\n  farther apart than the reference over\t12 mm\tup to 22 mm, above the reference by no more than its error\n"+
			"  30 mm above the umbilicus\t24 mm\tdoubtful landmark\n  at the umbilicus\t21 mm\n  20 mm below the umbilicus\tnot known: no edge\n"+
			"thickest structure in the left groin\tnot assessed: g\nthickest structure in the right groin\tnot assessed: g\nheight above the opening of the diaphragm\tnot assessed: h\n",
		"wall", testSeries)
	printed(t, `{"wall":{"assessedShare":1,"midline":{"assessable":true,"widest":{"value":9,"unit":"mm"},"widestLocation":{"slice":7,"levelUnknown":"the vertebral column was not measured",
		"fromUmbilicusMm":{"value":-5,"certain":true},"fromXiphoidMm":{"value":-80,"certain":true}}}}}`,
		"looked at\t100 % of the front and side wall\nlargest distance between the rectus muscles\t9 mm\n  at\tslice 7\tno level: the vertebral column was not measured\n"+
			"  above the umbilicus\t-5 mm\n  above the xiphoid process\t-80 mm\n"+
			"thickest structure in the left groin\tnot assessed: \nthickest structure in the right groin\tnot assessed: \nheight above the opening of the diaphragm\tnot assessed: \n",
		"wall", testSeries)
}

func TestDicomBowelPrintsCoverageFirst(t *testing.T) {
	printed(t, `{"bowel":{"coverage":{"tracedShare":{"value":0.6},"statement":"Only this part."},"contents":{"gasMl":{"value":100,"uncertainty":{"low":95,"high":103}}},
		"gasOutsideBowelMl":{"value":0},"levels":[{}],"widest":[{"class":"largeBowelLike","quadrant":"lowerLeft","calibreMm":{"value":50}}],
		"outpouchingsByQuadrant":[{"quadrant":"lowerLeft","count":{"value":4}}],"gasUnclear":[{},{}],"limits":["l"]},
		"masks":{"gas":"g","segments":[{"segment":1,"class":"largeBowelLike","key":"s"}]}}`,
		"followed\t60 % of what may be bowel\nOnly this part.\ngas\t100 (95 to 103) ml\nfluid below gas\t-\nstool and contrast agent\t-\ngas outside bowel\t0 ml\ngas-fluid levels\t1\n"+
			"widest calibre\tlargeBowelLike lowerLeft\t50 mm\noutpouchings\tlowerLeft\t4\npockets of gas that may be a loop\t2\nmask\tsegment 1 largeBowelLike\ts\nmask\tgas\tg\nlimit: l\n",
		"bowel", testSeries)
}

func TestDicomVesselsPrintWhyThereIsNoTree(t *testing.T) {
	printed(t, `{"vessels":{"contrast":{"statement":"No contrast agent."},"treeAvailable":false,"treeStatement":"The blood holds none.","smallestCalibreMm":3,
		"systems":[{"system":"arterial","available":false}],"venaCava":{"approximate":true,"stations":[{},{}]},"calcium":{"volumeMm3":{"value":40}}}}`,
		"No contrast agent.\nno branches were followed\tThe blood holds none.\nsmallest diameter the scan supports\t3 mm\nvena cava\t2 cross-sections\toutline is an approximation\n"+
			"calcium in the walls of vessels other than the aorta\t40 mm³\n", "vessels", testSeries)
	printed(t, `{"vessels":{"contrast":{"statement":"Arterial."},"treeAvailable":true,"smallestCalibreMm":3,
		"systems":[{"system":"arterial","available":true,"vessels":[{"name":"renalArteryLeft","originMm":{"value":6},"typicalMm":{"value":5.5},"lengthMm":{"value":40},"calciumMm3":{"value":0}},{"name":"unnamed"}],
			"coverage":{"statement":"2 segments.","unresolved":[{"name":"unnamed","statement":"Too thin."}]}}],"venaCava":{"stations":[]},
		"placesToReview":[{"kind":"narrowing","name":"renalArteryLeft","distanceMm":10,"measurement":"diameterPercent","value":{"value":60},"unit":"%","comparison":{"value":6},"threshold":50,
			"centre":{"voxel":{"slice":1,"row":2,"column":3}},"reasons":["It is thinner."],"confidence":0.8}]},
		"masks":{"arterial":"a","places":[{"place":0,"key":"p"}]}}`,
		"Arterial.\nsmallest diameter the scan supports\t3 mm\narterial\tdiameter behind the origin\tusual diameter\tlength\tcalcium\n  renalArteryLeft\t6 mm\t5.5 mm\t40 mm\t0 mm³\n  without a name\t1\n"+
			"  2 segments.\n  not measured\tunnamed\tToo thin.\nvena cava\t0 cross-sections\toutline shows\ncalcium in the walls of vessels other than the aorta\t-\n"+
			"to review\trenalArteryLeft\tnarrowing\t10 mm from its beginning\tat 1,2,3\n  diameterPercent\t60 % against 6 mm\tlimit 50\n  It is thinner.\n  clarity in the pictures 0.8 of 1, no probability\n"+
			"mask\tplace 1\tp\nmask\tarterial\ta\n", "vessels", testSeries)
}

func TestDicomWallComparisons(t *testing.T) {
	const dates = `{"beforeDate":"2024-01-10","afterDate":"2025-01-09","comparison":`
	const first = "from 2024-01-10 to 2025-01-09\n"
	printed(t, dates+`{"midline":{"measurement":"widthMm","before":20,"after":24,"unit":"mm","change":4,"uncertainty":{"plusMinus":5},"beyondMeasurementError":false},
		"places":[{"kind":"possibleWallDefect","location":"midline","status":"both","changes":[{"measurement":"volumeMl","before":1,"after":9,"unit":"ml","change":8,"beyondMeasurementError":true}]},
			{"kind":"possibleGroinProtrusion","side":"left","location":"groin","status":"onlyBefore"}],"warnings":["w"]}}`,
		first+"widthMm\t20 to 24 mm\tchange 4 +/- 5, within its error\nmidline\tpossibleWallDefect\tat both dates\n  volumeMl\t1 to 9 ml\tchange 8, larger than its error\n"+
			"left groin\tpossibleGroinProtrusion\tat the earlier date only\nwarning: w\n", "wall-compare", testSeries, testLater)

	change := `{"before":{"value":2},"after":{"value":5},"change":3,"beyondMeasurementError":true`
	printed(t, dates+`{"contents":{"gasMl":`+change+`},"fluidMl":`+change+`},"denseMl":`+change+`}},"gasOutsideBowelMl":`+change+`},"levels":`+change+`,"notJudged":"another position"},
		"widest":[{"class":"largeBowelLike","calibreMm":`+change+`}},{"class":"smallBowelLike","calibreMm":null}],"outpouchings":[{"quadrant":"lowerLeft","count":`+change+`}}],
		"calibreChanges":[{"status":"onlyAfter"},{"status":"both","calibreRatio":`+change+`}}],"limits":["l"]}}`,
		first+"gas\t2 to 5 ml\tchange 3\tlarger than its error, differs from hour to hour\nfluid below gas\t2 to 5 ml\tchange 3\tlarger than its error, differs from hour to hour\nstool and contrast agent\t2 to 5 ml\tchange 3\tlarger than its error, differs from hour to hour\n"+
			"gas outside bowel\t2 to 5 ml\tchange 3\tlarger than its error, differs from hour to hour\ngas-fluid levels\t2 to 5 \tchange 3\tnot judged: another position\nwidest calibre largeBowelLike\t2 to 5 mm\tchange 3\tlarger than its error, differs from hour to hour\n"+
			"outpouchings lowerLeft\t2 to 5 \tchange 3\tlarger than its error\nabrupt change of the calibre\tat the later date only\nabrupt change of the calibre\tat both dates\n"+
			"  wide over narrow side\t2 to 5 \tchange 3\tlarger than its error\nlimit: l\n", "bowel-compare", testSeries, testLater)

	printed(t, dates+`{"phase":"arterial","calcium":{"measurement":"calciumMm3","unit":"mm³","values":`+change+`}},
		"vessels":[{"name":"renalArteryLeft","changes":[{"measurement":"narrowingPercent","unit":"%","values":`+change+`,"notJudged":"another place"}}]}],
		"changesToReview":[{"vessel":"","measurement":"calciumMm3","unit":"mm³","values":`+change+`}},{"vessel":"renalArteryLeft","measurement":"originMm","unit":"mm","values":`+change+`}}],
		"onlyBefore":["splenicVein","portalVein"],"onlyAfter":[],"warnings":["w"]}}`,
		first+"contrast agent at both dates\tarterial\nall vessels but the aorta\tcalciumMm3\t2 to 5 mm³\tchange 3, larger than its error\nrenalArteryLeft\tnarrowingPercent\t2 to 5 %\tchange 3, not judged: another place\n"+
			"to review all vessels but the aorta\tcalciumMm3\t2 to 5 mm³\tchange 3, larger than its error\nto review renalArteryLeft\toriginMm\t2 to 5 mm\tchange 3, larger than its error\n"+
			"at the earlier date only\tsplenicVein, portalVein\nwarning: w\n", "vessels-compare", testSeries, testLater)
}

// The server may have to make other analyses first, so the client waits longer.
func TestDicomAnalysisWaitsForWhatComesFirst(t *testing.T) {
	if a := (dicomAnalysis{before: 2}); a.wait(2) != 6*75*time.Second || (dicomAnalysis{}).wait(1) != 75*time.Second {
		t.Errorf("%v", a.wait(2))
	}
}

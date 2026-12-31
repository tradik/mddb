package reference

// Statement goes with every assessment.
const Statement = "Reference ranges come from the cited study groups. They differ between populations and scanners and were not validated by this software. The clinician decides what a value means for the patient."

// words are the strings of a rendered assessment in one language. The
// definitions, reasons and notes come with the results.
type words struct {
	value, even, uneven, least, group, groupAlone, persons, women, men, both, expected string
	percentile, exactly, below, above, central, outer, beyondFrom, beyondTo            string
	within, overlap, clear, cutOff, atCutOff, source, definition                       string
	note, notApplicable, agreement, differ, none, statement                            string

	sides, measurements, places map[string]string
}

func wordsOf(lang string) words {
	switch lang {
	default: // further languages go here
		return words{
			value: "%s, %s: %s.\n", even: "%g ± %g %s", uneven: "%g %s (%g to %g given the measurement error)", least: "at least %g %s",
			group: "In the cited study group (%s, %s)", groupAlone: "Cited study group: %s, %s", persons: "n = %d", women: "women", men: "men", both: "women and men", expected: "the expected value is %s %s",
			percentile: "this lies %s (range: %s to %s, given the measurement error)", exactly: "at the %s percentile", below: "below the %s percentile", above: "above the %s percentile",
			central: "%s the central 95 %% of the cited study group (%g to %g %s)", outer: "between the %s and the %s percentile of the cited study group (%g to %g %s)",
			beyondFrom: "the %s percentile of the cited study group (%g %s)", beyondTo: "the %s percentile of the cited study group (%g %s)",
			within: "The value lies %s", overlap: "but the interval of the measurement error reaches across a limit", clear: "and so does the whole interval of the measurement error",
			cutOff: "The value lies %s the cut-off of %g %s published by %s", atCutOff: "derived against %s; the study marks values %s it",
			source:     "Source: %s. %s %d;%s:%s. doi:%s. Numbers checked against the %s. Population: %s, n = %d. %s",
			definition: "Definition in the study: %s", note: "Note: %s", notApplicable: "%s: not applicable, because %s.",
			agreement: "%d studies give a percentile; they range from %s to %s.", differ: " They place the value on different sides of their ranges.",
			none: "The table has no reference values for this measurement.\n", statement: Statement,
			sides: map[string]string{SideWithin: "within", SideAbove: "above", SideBelow: "below", "abstract": "abstract", "fullText": "full text"},
			measurements: map[string]string{
				VolumeMl: "Volume", MeanHu: "Mean density", LiverMinusSpleenHu: "Density of the liver less that of the spleen",
				TrabecularHu: "Density of the trabecular bone", EquivalentMm: "Diameter of the circle of the same area",
				VisceralFatCm2: "Visceral fat", SubcutaneousFatCm2: "Subcutaneous fat", MuscleCm2: "Muscle", MuscleHu: "Density of the muscle",
				AnteriorMm: "Height of the disc space in front", MiddleMm: "Height of the disc space in the middle", PosteriorMm: "Height of the disc space at the back",
			},
			places: map[string]string{
				AortaDescending: "descending aorta at the right pulmonary artery", AortaAboveCeliac: "aorta above the coeliac trunk",
				AortaBelowRenal: "aorta below the renal arteries", AortaAboveBifurcation5cm: "aorta 5 cm above the bifurcation",
				AortaAtBifurcation: "aorta just above the bifurcation",
			},
		}
	}
}

package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"mddb/internal/locate"
)

// The words a report says codes in.

var dicomReportOrgans = map[string]string{
	string(locate.Liver): "liver", string(locate.Spleen): "spleen", string(locate.LeftKidney): "left kidney",
	string(locate.RightKidney): "right kidney", string(locate.Gallbladder): "gallbladder",
	string(locate.Stomach): "stomach", string(locate.Pancreas): "pancreas, body and tail", string(locate.UrinaryBladder): "urinary bladder",
	string(locate.LeftPsoas): "left psoas muscle", string(locate.RightPsoas): "right psoas muscle",
	string(locate.LeftLung): "left lung", string(locate.RightLung): "right lung", string(locate.LeftRibs): "left ribs", string(locate.RightRibs): "right ribs",
	string(locate.LeftHipBone): "left hip bone", string(locate.RightHipBone): "right hip bone", string(locate.Sacrum): "sacrum",
	string(locate.LeftFemoralHead): "left femoral head", string(locate.RightFemoralHead): "right femoral head",
}

var dicomReportKinds = map[string]string{
	"possibleStone": "possible stone", "possibleBladderStone": "possible stone in the urinary bladder", "vesselCalcification": "calcium in the wall of a blood vessel",
	"parenchymalCalcification": "calcium in the tissue of the organ", "undetermined": "small dense spot of undetermined kind",
	"lowLiverDensity": "low density of the liver, which can be a sign of fat in the liver",
	"lower":           "part of the organ that is less dense than the rest", "higher": "part of the organ that is denser than the rest",
	"unusual": "part of the organ that looks unlike the places it was compared with",
}

var dicomReportPlaces = map[string]string{
	"collectingSystem": "where the urine collects", "hilum": "where the blood vessels enter the organ", "parenchyma": "in the tissue of the organ",
	"lumen": "inside the organ", "upper": "upper third", "middle": "middle third", "lower": "lower third",
	"upperRight": "upper right part", "upperLeft": "upper left part", "lowerRight": "lower right part", "lowerLeft": "lower left part",
}

// placeWords puts the names of places together.
func placeWords(codes ...string) string {
	var words []string
	for _, code := range codes {
		if w := dicomReportPlaces[code]; w != "" {
			words = append(words, w)
		}
	}
	return strings.Join(words, ", ")
}

// daysBetween counts the days between two dates, nil when one is not known.
func daysBetween(from, to string) *int {
	a, errA := time.Parse(time.DateOnly, from)
	b, errB := time.Parse(time.DateOnly, to)
	if errA != nil || errB != nil {
		return nil
	}
	return new(int(math.Round(b.Sub(a).Hours() / 24)))
}

const dicomDaysPerYear = 365.25

// timeBefore says how long before a scan another one was made, without a date.
func timeBefore(earlier, scan string) string {
	days := daysBetween(earlier, scan)
	if days == nil {
		return "at an unknown time"
	}
	months := math.Round(float64(*days) / (dicomDaysPerYear / 12))
	switch {
	case *days == 0:
		return "this scan"
	case months < 1:
		return "less than a month before this scan"
	case months < 24:
		return fmt.Sprintf("about %g months before this scan", months)
	}
	return fmt.Sprintf("about %g years before this scan", math.Round(months/6)/2)
}

// dicomTimeOf is before the time that stands for a date in a sentence.
const dicomTimeOf = "the time of "

var isoDate = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)

// withoutDates says the time before the scan in place of each date.
func withoutDates(text, scan string) string {
	return isoDate.ReplaceAllStringFunc(text, func(date string) string { return dicomTimeOf + timeBefore(date, scan) })
}

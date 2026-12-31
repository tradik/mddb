package main

import (
	"fmt"
	"math"

	"mddb/internal/stats"
	"mddb/internal/wall"
)

// Where the rectus muscles are apart, in words. A distance alone does not tell a
// wide place at the umbilicus from the angle of the ribs.

var wallStandardLabels = map[string]string{
	wall.PlaceAboveUmbilicus: "above the umbilicus", wall.PlaceAtUmbilicus: "at the umbilicus", wall.PlaceBelowUmbilicus: "below the umbilicus",
}

// cmWords is a length in cm.
func cmWords(mm float64, u *stats.Uncertainty) string {
	return plainAmount(stats.Rounded(mm/10, 1), "cm", u.Times(0.1, 1))
}

// landmarkWords is a height over a landmark, positive towards the head.
func landmarkWords(d *wall.LandmarkDistance, landmark string) string {
	if d.Value == nil {
		return "distance from the " + landmark + " not determined"
	}
	side := " above the "
	if *d.Value < 0 {
		side = " below the "
	}
	text := cmWords(math.Abs(*d.Value), d.Uncertainty) + side + landmark
	if !d.Certain {
		text += ", whose place is doubtful"
	}
	return text
}

func levelWords(level, reason string) string {
	switch {
	case level != "":
		return "at " + level
	case reason != "":
		return "level not determined (" + reason + ")"
	}
	return "level not determined"
}

// midlineWidest is the largest distance with its place.
func midlineWidest(m *wall.Midline) string {
	text := sentenceStart(dicomReportLabels["midlineWidestMm"]) + ": " + plainMeasure("midlineWidestMm", m.Widest.Value, m.Widest.Uncertainty) + ", "
	at := m.WidestLocation
	if at == nil {
		return text + levelWords("", "") + "."
	}
	text += levelWords(at.Level, at.LevelUnknown) + ", " + landmarkWords(&at.FromUmbilicusMm, "umbilicus") + ", " + landmarkWords(&at.FromXiphoidMm, "xiphoid process") + "."
	if at.NearCostalMargin {
		text += " A rib lies next to it, so the width can be that of the angle of the ribs."
	}
	return text
}

// midlineOver is the height over which the distance is larger than the reference.
func midlineOver(w *wall.Wall) (out []string) {
	limit := dicomNumber(w.Options.MidlineReferenceMm) + " mm"
	for i := range w.Midline.AboveReference {
		p := &w.Midline.AboveReference[i]
		least := ""
		if p.AtLeast {
			least = "at least "
		}
		text := fmt.Sprintf("Rectus muscles more than %s apart over %s%s of height", limit, least, cmWords(p.LengthMm.Value, p.LengthMm.Uncertainty))
		if p.TopLevel != "" && p.BottomLevel != "" {
			text += ", from " + p.TopLevel + " to " + p.BottomLevel
		} else {
			text += ", levels not determined"
		}
		text += fmt.Sprintf(", at most %s mm", dicomNumber(p.WidestMm))
		if !p.BeyondMeasurementError {
			text += ", which is not above it by more than the measurement error"
		}
		out = append(out, text+".")
	}
	if len(out) == 0 {
		out = []string{"Rectus muscles nowhere more than " + limit + " apart over 10 mm of height or more where they were measured."}
	}
	return out
}

func midlineStandard(p *wall.StandardPlace) string {
	place := wallStandardLabels[p.Place]
	if p.FromUmbilicusMm != 0 {
		place = dicomNumber(math.Abs(p.FromUmbilicusMm)/10) + " cm " + place
	}
	text := "Distance between the rectus muscles " + place + ": "
	if p.WidthMm == nil {
		return text + sentence(joinWords(dicomNotMeasured, p.Reason))
	}
	text += plainMeasure("midlineWidestMm", p.WidthMm.Value, p.WidthMm.Uncertainty)
	if p.Level != "" {
		text += ", at " + p.Level
	}
	if !p.Certain {
		text += ", but the place of the umbilicus is doubtful"
	}
	return text + "."
}

// midlineNotes are for a midline that was measured.
func midlineNotes(w *wall.Wall) (out []string) {
	if w.Midline.Widest == nil {
		return nil
	}
	out = append([]string{midlineWidest(&w.Midline)}, midlineOver(w)...)
	for i := range w.Midline.StandardPlaces {
		out = append(out, midlineStandard(&w.Midline.StandardPlaces[i]))
	}
	return out
}

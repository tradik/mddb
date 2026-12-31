package main

import (
	"fmt"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/spine"
)

// The sections spine, aorta and body of a report: the result of the study, and in
// overTime those of all dates up to it (dicom_report_history.go). A report takes
// the results there are (dicom_analysis_saved.go) and measures none itself.

func (s *dicomReportSection) note(format string, args ...any) {
	s.Notes = append(s.Notes, fmt.Sprintf(format, args...))
}

// close adds the marks, or that there are none, and the warnings.
func (s *dicomReportSection) close(marks, warnings []string) {
	for _, mark := range marks {
		s.note(dicomToReview+"%s", mark)
	}
	if len(marks) == 0 {
		s.note(dicomNothingMarked)
	}
	s.warnings(warnings)
}

func (s *dicomReportSection) warnings(list []string) {
	for _, w := range list {
		s.note("Warning: %s", w)
	}
}

const dicomNothingMarked = "Nothing reached a limit. That does not mean that nothing is there."

func spineMarks(sp *spine.Spine) []string {
	var out []string
	for _, m := range newDicomSpineBrief(sp).LevelsToReview {
		out = append(out, m.words(nil, m.Label))
	}
	return out
}

func reportSpine(sp *spine.Spine) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	l.add("vertebraeMeasured", new(float64(len(sp.Vertebrae))), nil)
	l.add("levelsToReview", new(float64(len(sp.LevelsToReview))), nil)
	s.Measures = l
	s.note("No error is worked out for the measurements of the spine.")
	if !sp.LabelsCertain {
		s.note("The names of the vertebrae are not certain: they are counted from the top of the scan.")
	}
	s.close(spineMarks(sp), sp.Warnings)
	return s
}

func aortaMarks(a *aorta.Aorta) []string {
	var out []string
	for _, m := range newDicomAortaBrief(a).PlacesToReview {
		out = append(out, m.words(&m.Uncertainty, dicomZoneLabels[aorta.Zone(m.Zone)], m.Level))
	}
	return out
}

func reportAorta(a *aorta.Aorta) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	l.addAorta(a)
	var but aorta.Zone // the part the largest diameter is given for already
	if st := widestStation(a); st != nil {
		but = st.Zone
	}
	l.addZones(a, but)
	s.Measures = l
	if !a.ZonesCertain {
		s.note("The parts of the aorta are not certain.")
	}
	if a.Calcium.NoScoreReason != "" {
		s.note("No calcium score: %s", a.Calcium.NoScoreReason)
	}
	s.close(aortaMarks(a), a.Warnings)
	return s
}

// addAorta adds what is measured of the whole aorta.
func (l *dicomMeasures) addAorta(a *aorta.Aorta) {
	at := ""
	if st := widestStation(a); st != nil {
		if at = dicomZoneParts[st.Zone]; st.Level != "" {
			at += " at " + st.Level
		}
	}
	l.addPlace(dicomAortaMax, at, &a.Summary.MaxMm, &a.Summary.MaxUncertainty)
	l.add("aortaLengthMm", &a.Summary.LengthMm, &a.Summary.LengthUncertainty)
	l.add("aortaTortuosity", &a.Summary.Tortuosity, &a.Summary.TortuosityUncertainty)
	l.add("aortaCalciumMm3", &a.Calcium.VolumeMm3, &a.Calcium.VolumeUncertainty)
	l.add("aortaCalciumScore", a.Calcium.Score, a.Calcium.ScoreUncertainty)
}

func reportBody(b *bodycomp.Body) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	s.bounds = l.addBody(b)
	for _, name := range s.bounds {
		s.note("%s is at least this large: a part of the body was outside the scanned field.", sentenceStart(dicomReportLabels[name]))
	}
	s.Measures = l
	certain := "found by the vertebrae"
	if !b.Reference.LevelCertain {
		certain = "which is not certain"
	}
	s.note("Means over %s mm to each side of the level %s, %s.", dicomNumber(b.Reference.SlabMm), b.Reference.Level, certain)
	s.warnings(b.Warnings)
	return s
}

// addBody adds the values at the level and the volumes, and returns the names of those that are lower
// bounds.
func (l *dicomMeasures) addBody(b *bodycomp.Body) (bounds []string) {
	m, t := &b.Reference.Slab, &b.Totals
	for _, v := range []struct {
		name  string
		value *measured.Value
	}{
		{"bodyAreaCm2", &m.BodyAreaCm2}, {"circumferenceMm", &m.CircumferenceMm}, {"subcutaneousFatCm2", &m.SubcutaneousFatCm2},
		{"visceralFatCm2", &m.VisceralFatCm2}, {"visceralToSubcutaneous", m.VisceralToSubcutaneous},
		{"intermuscularFatCm2", &m.IntermuscularFatCm2}, {"muscleCm2", &m.MuscleCm2}, {"muscleMeanHu", m.MuscleHu},
		{"trunkVolumeMl", &t.BodyMl}, {"subcutaneousFatMl", &t.SubcutaneousFatMl}, {"visceralFatMl", &t.VisceralFatMl},
	} {
		if v.value == nil {
			continue
		}
		l.add(v.name, &v.value.Value, intervalError(v.value.Value, &v.value.Uncertainty))
		if v.value.LowerBound {
			bounds = append(bounds, v.name)
		}
	}
	return bounds
}

// analyses are the sections there are.
func (r *dicomReport) analyses() []*dicomReportSection {
	var out []*dicomReportSection
	for _, s := range []*dicomReportSection{r.Spine, r.Aorta, r.Body, r.Wall, r.Bowel, r.Vessels, r.Appendix, r.Entheses} {
		if s != nil {
			out = append(out, s)
		}
	}
	return out
}

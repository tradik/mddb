package main

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Results of other examinations, as a clinician enters them: an event of the kind
// result (dicom_events.go) with items, such as the values of a blood test, or the
// conclusion of a report. The server keeps names, units and ranges as they were
// typed. It converts nothing and judges nothing.

const (
	dicomEventNote   = "note"   // what a clinician noted after a study or an event
	dicomEventResult = "result" // the result of another examination

	dicomResultMaxItems      = 100
	dicomResultMaxText       = 200  // characters of a name, a value in words or a range in words
	dicomResultMaxUnit       = 40   // characters
	dicomResultMaxConclusion = 5000 // characters

	dicomExaminationBlood = "blood"
	dicomExaminationUrine = "urine"
	dicomExaminationStone = "stoneComposition"
	dicomExaminationOther = "other"
)

// dicomExaminations are the types of an examination. A new one needs its name
// here and nothing else.
var dicomExaminations = []string{dicomExaminationBlood, dicomExaminationUrine, "urine24h", dicomExaminationStone, "histology", "ultrasound", "xray", "mri",
	"densitometry", "endoscopy", "ecg", "echocardiography", dicomExaminationOther}

// dicomResultFlags are how the laboratory marked a value itself.
var dicomResultFlags = []string{"low", "normal", "high", "unknown"}

// dicomResultNames are names that identify nobody. Any other name, and any unit
// that is not in dicomEventUnits or dicomResultUnits, was typed and stays out of a
// de-identified answer.
var (
	dicomResultNames = slices.Concat(dicomEventTests, []string{"citrate", "oxalate", "cystine", "volume", "ph", "density", "erythrocytes", "platelets", "hba1c",
		"calciumOxalate", "calciumOxalateMonohydrate", "calciumOxalateDihydrate", "calciumPhosphate", "struvite",
		"boneMineralDensity", "tScore", "zScore", "ejectionFraction", "heartRate", "size", "length", "width"})
	dicomResultUnits = []string{"mm", "cm", "ml", "mL", "L", "g/cm2", "g/cm3", "bpm", "ms", "g", "mg", "kg"}
)

// dicomResultItem is one line of a result.
type dicomResultItem struct {
	Name string `json:"name"`
	// An item has a Value, or Text for one in words.
	Value *float64 `json:"value,omitempty"`
	Text  string   `json:"text,omitempty"`
	Unit  string   `json:"unit,omitempty"`
	// Low, High and RangeText are the reference range printed on the result.
	Low       *float64 `json:"low,omitempty"`
	High      *float64 `json:"high,omitempty"`
	RangeText string   `json:"rangeText,omitempty"`
	// Flag is how the laboratory marked the value: low, normal, high or unknown.
	Flag string `json:"flag,omitempty"`

	series string // names what was measured, over the dates
}

// checkResult refuses a result, or a part of one, that says nothing.
func (f *dicomEventFields) checkResult() error {
	if f.Kind != dicomEventResult {
		if f.Examination != "" || len(f.Items) > 0 || f.Conclusion != "" {
			return dicomInvalid("examination, items and conclusion belong to the kind %s", dicomEventResult)
		}
		return nil
	}
	f.Conclusion = cleanModelText(f.Conclusion)
	switch {
	case len(f.Items) == 0 && f.Conclusion == "":
		return dicomInvalid("a result needs items or a conclusion")
	case len(f.Items) > dicomResultMaxItems:
		return dicomInvalid("a result has at most %d items", dicomResultMaxItems)
	}
	for i := range f.Items {
		if err := f.Items[i].check(); err != nil {
			return err
		}
	}
	return checkDicomLength("conclusion", f.Conclusion, dicomResultMaxConclusion)
}

func (i *dicomResultItem) check() error {
	for _, text := range []*string{&i.Name, &i.Text, &i.Unit, &i.RangeText} {
		*text = strings.Join(strings.Fields(cleanModelText(*text)), " ")
	}
	switch {
	case i.Name == "":
		return dicomInvalid("an item needs a name")
	case (i.Value == nil) == (i.Text == ""):
		return dicomInvalid("the item %q needs a value or a text", i.Name)
	case i.Low != nil && i.High != nil && *i.Low > *i.High:
		return dicomInvalid("low is above high in the item %q", i.Name)
	case i.Flag != "" && !slices.Contains(dicomResultFlags, i.Flag):
		return dicomInvalid("flag must be one of %s", strings.Join(dicomResultFlags, ", "))
	}
	for _, field := range []struct {
		name, text string
		most       int
	}{{"the name of an item", i.Name, dicomResultMaxText}, {"text", i.Text, dicomResultMaxText}, {"rangeText", i.RangeText, dicomResultMaxText}, {"unit", i.Unit, dicomResultMaxUnit}} {
		if err := checkDicomLength(field.name, field.text, field.most); err != nil {
			return err
		}
	}
	return nil
}

func checkDicomLength(name, text string, characters int) error {
	if utf8.RuneCountInString(text) > characters {
		return dicomInvalid("%s is longer than %d characters", name, characters)
	}
	return nil
}

// inSeries are the items of a result, each with the name of its series: values of
// one examination with the same name and unit belong together.
func (f *dicomEventFields) inSeries() []dicomResultItem {
	items := slices.Clone(f.Items)
	for i := range items {
		items[i].series = resultSeries(f.Examination, items[i].Name, items[i].Unit)
	}
	return items
}

func resultSeries(examination, name, unit string) string {
	return strings.ToLower(examination + "\n" + name + "\n" + unit)
}

// withoutTypedText keeps of an item the numbers, and a name and a unit that are
// known.
func (i *dicomResultItem) withoutTypedText() {
	i.Text, i.RangeText = "", ""
	if !slices.Contains(dicomResultNames, i.Name) {
		i.Name = dicomExaminationOther
	}
	if !slices.Contains(dicomEventUnits, i.Unit) && !slices.Contains(dicomResultUnits, i.Unit) {
		i.Unit = ""
	}
}

// words are the value of an item with its range, for the text of a report.
func (i *dicomResultItem) words() string {
	text := i.Text
	if i.Value != nil {
		text = strings.TrimSpace(dicomNumber(*i.Value) + " " + i.Unit)
	}
	switch low, high := i.Low, i.High; {
	case low != nil && high != nil:
		text += ", stated range " + dicomNumber(*low) + " to " + dicomNumber(*high)
	case low != nil:
		text += ", stated range from " + dicomNumber(*low)
	case high != nil:
		text += ", stated range up to " + dicomNumber(*high)
	case i.RangeText != "":
		text += ", stated range " + i.RangeText
	}
	if i.Flag != "" {
		text += ", marked " + i.Flag + " by the laboratory"
	}
	return i.Name + ": " + text
}

// examinationOf is where a laboratory value belongs among the examinations.
func examinationOf(kind, examination, test string) string {
	switch {
	case kind == dicomEventResult:
		return examination
	case test == "stoneAnalysis":
		return dicomExaminationStone
	case strings.HasPrefix(test, dicomExaminationUrine):
		return dicomExaminationUrine
	case test == dicomEventOther:
		return dicomExaminationOther
	}
	return dicomExaminationBlood
}

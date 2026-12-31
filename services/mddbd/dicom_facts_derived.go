package main

import (
	"math"
	"slices"
	"strings"

	"mddb/internal/stats"
)

// Values worked out from facts about the patient and measurements. The report and
// the history take them from here. None is set against a normal range.

type dicomDerivedKind struct {
	name string
	// facts it needs, and the measurement it divides, empty for one that comes from
	// facts alone.
	facts    []string
	measured string
	// parts is the same measurement of a part, which gets a value of its own.
	parts   string
	formula string
	digits  int
	// of gives what the measurement is divided by, or the value itself.
	of func(heightM, weightKg float64) float64
}

func (k *dicomDerivedKind) divides(name string) bool {
	return name != "" && (name == k.measured || name == k.parts)
}

// The values of dicomDerivedInput.Kind.
const (
	dicomInputStated   = "stated"
	dicomInputMeasured = "measured"

	dicomDerivedAge = "ageYears"
	dicomPerSurface = " / body surface area (Mosteller)"
	dicomPerHeight2 = " / height²"
	// dicomSourceBirthYear: the birthday is not known.
	dicomSourceBirthYear = "yearOfBirth"
)

func dicomSurfaceArea(heightM, weightKg float64) float64 {
	return math.Sqrt(heightM * 100 * weightKg / 3600)
}

func dicomSquared(heightM, _ float64) float64 { return heightM * heightM }

var (
	dicomHeightOnly = []string{dicomMetaPatientHeight}
	dicomBothSizes  = []string{dicomMetaPatientHeight, dicomMetaPatientWeight}

	dicomDerivedKinds = []dicomDerivedKind{
		{name: dicomDerivedAge, facts: []string{dicomFactBirthYear}, formula: "year of the study - year of birth"},
		{name: "bodyMassIndex", facts: dicomBothSizes, formula: "weight" + dicomPerHeight2, digits: 1,
			of: func(h, w float64) float64 { return w / (h * h) }},
		{name: "bodySurfaceAreaM2", facts: dicomBothSizes, formula: "square root of (height in cm × weight in kg / 3600) (Mosteller)", digits: 2, of: dicomSurfaceArea},
		{name: "organVolumeIndex", facts: dicomBothSizes, measured: "volumeMl", formula: "volume" + dicomPerSurface, digits: 1, of: dicomSurfaceArea},
		{name: "aortaSurfaceIndex", facts: dicomBothSizes, measured: dicomAortaMax, parts: dicomAortaPartMax, formula: "largest diameter" + dicomPerSurface, digits: 1, of: dicomSurfaceArea},
		{name: "aortaHeightIndex", facts: dicomHeightOnly, measured: dicomAortaMax, parts: dicomAortaPartMax, formula: "largest diameter / height", digits: 1,
			of: func(h, _ float64) float64 { return h }},
		{name: "muscleIndex", facts: dicomHeightOnly, measured: "muscleCm2", formula: "area" + dicomPerHeight2, digits: 1, of: dicomSquared},
		{name: "subcutaneousFatIndex", facts: dicomHeightOnly, measured: "subcutaneousFatCm2", formula: "area" + dicomPerHeight2, digits: 1, of: dicomSquared},
		{name: "visceralFatIndex", facts: dicomHeightOnly, measured: "visceralFatCm2", formula: "area" + dicomPerHeight2, digits: 1, of: dicomSquared},
		{name: "intermuscularFatIndex", facts: dicomHeightOnly, measured: "intermuscularFatCm2", formula: "area" + dicomPerHeight2, digits: 1, of: dicomSquared},
	}
)

func unlockedBy(fact string) []string {
	out := []string{}
	for i := range dicomDerivedKinds {
		if slices.Contains(dicomDerivedKinds[i].facts, fact) {
			out = append(out, dicomDerivedKinds[i].name)
		}
	}
	return out
}

// dicomDerived is a calculated value. Its uncertainty is that of the measurement:
// nobody knows how exact a stated number is.
type dicomDerived struct {
	Name string `json:"name"`
	// At is the organ of an organ volume.
	At          string             `json:"at,omitempty"`
	Value       float64            `json:"value"`
	Unit        string             `json:"unit"`
	Uncertainty *stats.Uncertainty `json:"uncertainty,omitempty"`
	// LowerBound: a part of what was measured lay outside the scan.
	LowerBound bool                `json:"lowerBound"`
	Formula    string              `json:"formula"`
	Inputs     []dicomDerivedInput `json:"inputs"`
}

type dicomDerivedInput struct {
	Name string `json:"name"`
	// Kind is stated or measured, Source clinician or dicom for a stated one.
	Kind          string  `json:"kind"`
	Source        string  `json:"source,omitempty"`
	Value         float64 `json:"value"`
	Unit          string  `json:"unit,omitempty"`
	Date          string  `json:"date,omitempty"`
	// MeasuredDaysFromStudy and OutsideWindow are those of the fact.
	MeasuredDaysFromStudy *int `json:"measuredDaysFromStudy,omitempty"`
	OutsideWindow         bool `json:"outsideWindow,omitempty"`
}

// dicomMeasuredInput is a measurement; At is the organ.
type dicomMeasuredInput struct {
	dicomReportMeasure

	lowerBound bool
}

// measuredIn picks the measurements of a section that something is derived from.
func measuredIn(s *dicomReportSection) (out []dicomMeasuredInput) {
	for _, m := range s.Measures {
		if slices.ContainsFunc(dicomDerivedKinds, func(k dicomDerivedKind) bool { return k.divides(m.Name) }) {
			out = append(out, dicomMeasuredInput{m, slices.Contains(s.bounds, m.Name)})
		}
	}
	return out
}

// derive calculates what the facts and the measurements allow. missing has the
// names of the values that lack a fact, by fact.
func (p *dicomPerson) derive(measured []dicomMeasuredInput) (values []dicomDerived, missing map[string][]string) {
	values, missing = []dicomDerived{}, map[string][]string{}
	for i := range dicomDerivedKinds {
		kind := &dicomDerivedKinds[i]
		of := []dicomMeasuredInput{{}}
		if kind.measured != "" {
			of = slices.DeleteFunc(slices.Clone(measured), func(m dicomMeasuredInput) bool { return !kind.divides(m.Name) })
		}
		if len(of) == 0 {
			continue
		}
		complete := true
		for _, fact := range kind.facts {
			if p.facts[fact] == nil {
				complete, missing[fact] = false, append(missing[fact], kind.name)
			}
		}
		for j := range of {
			if complete {
				if v := p.value(kind, &of[j]); v != nil {
					values = append(values, *v)
				}
			}
		}
	}
	return values, missing
}

func (p *dicomPerson) value(kind *dicomDerivedKind, from *dicomMeasuredInput) *dicomDerived {
	v := &dicomDerived{Name: kind.name, At: from.At, Unit: dicomReportCatalog[kind.name].unit, Formula: kind.formula, LowerBound: from.lowerBound}
	for _, fact := range kind.facts {
		f := p.facts[fact]
		v.Inputs = append(v.Inputs, dicomDerivedInput{fact, dicomInputStated, f.Source, *f.Value, f.Unit, f.Date, f.MeasuredDaysFromStudy, f.OutsideWindow})
	}
	switch {
	case kind.name == dicomDerivedAge:
		age, known := p.age(p.date)
		if !known {
			return nil
		}
		v.Value, v.Uncertainty = float64(age), stats.Combine(0, stats.Term{Source: dicomSourceBirthYear, PlusMinus: 1})
	case kind.measured == "":
		v.Value = roundTo(p.sized(kind), kind.digits)
	default:
		by := p.sized(kind)
		v.Value, v.Uncertainty = roundTo(from.Value/by, kind.digits), from.Uncertainty.Times(1/by, kind.digits+1)
		v.Inputs = append(v.Inputs, dicomDerivedInput{Name: from.Name, Kind: dicomInputMeasured, Value: from.Value, Unit: from.Unit})
	}
	return v
}

func (p *dicomPerson) sized(kind *dicomDerivedKind) float64 {
	weight := 0.0 // of no use to a value that does not name it
	if w := p.number(dicomMetaPatientWeight); w != nil {
		weight = *w
	}
	return kind.of(*p.number(dicomMetaPatientHeight), weight)
}

// dicomLimitNoFact starts the limits of a report that name a missing fact.
const dicomLimitNoFact = "Not calculated, because the report needs "

// missingFacts are the limits of a report about facts nobody entered.
func missingFacts(missing map[string][]string) (limits []string) {
	for i := range dicomFactKinds {
		if names := missing[dicomFactKinds[i].Fact]; names != nil {
			limits = append(limits, dicomLimitNoFact+dicomFactKinds[i].Fact+": "+strings.Join(names, ", ")+".")
		}
	}
	return limits
}

// deidentifyDerived takes the dates out of a list, and the age, which is given as a
// band instead, and rounds the sizes the values were calculated from.
func deidentifyDerived(values []dicomDerived) []dicomDerived {
	values = slices.DeleteFunc(values, func(v dicomDerived) bool { return v.Name == dicomDerivedAge })
	for i := range values {
		for j := range values[i].Inputs {
			in := &values[i].Inputs[j]
			in.Date, in.Value = "", *coarseSize(in.Name, &in.Value)
		}
	}
	return values
}

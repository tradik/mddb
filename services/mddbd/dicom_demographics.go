package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"mddb/internal/dicom"
)

// The sex, the age band, the weight and the height of a patient, stored with a study only with
// MDDB_DICOM_KEEP_DEMOGRAPHICS. They do not name a person, but together with a
// date they narrow down who it may be, so MCP clients get them under the same
// setting as the identifiers (mcp_identifiers.go). The age itself is never
// stored.

const (
	dicomAgeBandYears = 5
	// dicomAgeBandOldest starts the last band: few people are older, and one
	// of them would be easy to recognise.
	dicomAgeBandOldest = 90
	dicomOldestBand    = "90+"
)

// dicomDemographicKeys are the metadata keys of these facts.
var dicomDemographicKeys = []string{dicomMetaPatientSex, dicomMetaPatientAgeBand, dicomMetaPatientWeight, dicomMetaPatientHeight}

// dicomSexes are the values DICOM defines for the sex of a patient.
var dicomSexes = []string{"F", "M", "O"}

// setDemographics adds what the files state. What they do not state is left
// out.
func (m dicomMeta) setDemographics(id *dicom.Identity, studyDate string) {
	if slices.Contains(dicomSexes, id.PatientSex) {
		m.set(dicomMetaPatientSex, id.PatientSex)
	}
	m.set(dicomMetaPatientAgeBand, dicomAgeBand(id, studyDate))
	m.setPlausible(dicomMetaPatientWeight, id.PatientWeight, 0.3, 400, 1)
	m.setPlausible(dicomMetaPatientHeight, id.PatientSize, 0.2, 2.6, 2)
}

// setPlausible stores a number that a person can have. Forms are often left at
// 0 or filled in with another unit, and such a value is left out.
func (m dicomMeta) setPlausible(key string, v *float64, low, high float64, digits int) {
	if v != nil && *v >= low && *v <= high {
		m.set(key, dicomNumber(roundTo(*v, digits)))
	}
}

// dicomAgeBand is the band of the age on the date of the study, as "40-44";
// empty when the files give no age.
func dicomAgeBand(id *dicom.Identity, studyDate string) string {
	age, ok := dicomStatedAge(id.PatientAge)
	if !ok {
		age, ok = dicomAgeOn(id.PatientBirthDate, studyDate)
	}
	if !ok {
		return ""
	}
	return dicomBandOf(age)
}

// dicomBandOf is the band of an age in years.
func dicomBandOf(age int) string {
	if age >= dicomAgeBandOldest {
		return dicomOldestBand
	}
	start := age - age%dicomAgeBandYears
	return fmt.Sprintf("%d-%d", start, start+dicomAgeBandYears-1)
}

// dicomStatedAge reads an age string: three digits and D, W, M or Y. The
// result is in whole years.
func dicomStatedAge(text string) (int, bool) {
	perYear := map[byte]int{'D': 366, 'W': 53, 'M': 12, 'Y': 1}
	if len(text) != 4 || perYear[text[3]] == 0 {
		return 0, false
	}
	n, err := strconv.ParseUint(text[:3], 10, 16)
	return int(n) / perYear[text[3]], err == nil // #nosec G115 -- three digits
}

// dicomAgeOn is the age in whole years between two dates.
func dicomAgeOn(birth, study string) (int, bool) {
	born, errBorn := time.Parse(time.DateOnly, birth)
	day, errDay := time.Parse(time.DateOnly, study)
	if errBorn != nil || errDay != nil || day.Before(born) {
		return 0, false
	}
	age := day.Year() - born.Year()
	if day.Month() < born.Month() || day.Month() == born.Month() && day.Day() < born.Day() {
		age--
	}
	return age, true
}

// dicomDemographics are the facts comparable subjects are chosen by.
type dicomDemographics struct{ sex, ageBand string }

func (d dicomDemographics) known() bool { return d.sex != "" && d.ageBand != "" }

// near reports whether both are of the same sex and in the same or in
// adjacent age bands.
func (d dicomDemographics) near(o dicomDemographics) bool {
	first := func(band string) int {
		n, _ := strconv.Atoi(strings.TrimRight(strings.Split(band, "-")[0], "+"))
		return n
	}
	apart := first(d.ageBand) - first(o.ageBand)
	return d.sex == o.sex && apart >= -dicomAgeBandYears && apart <= dicomAgeBandYears
}

// demographicsOf are the facts that hold for the study a mask belongs to; empty when
// they are not known or cannot be read, which the answer reports as unknown.
func (s *Server) demographicsOf(ctx context.Context, collection string, mask *dicomMaskInfo) dicomDemographics {
	p, err := s.personOfSeries(ctx, collection, mask.SeriesKey)
	if err != nil {
		return dicomDemographics{}
	}
	d := dicomDemographics{ageBand: p.ageBand}
	if sex := p.facts[dicomMetaPatientSex]; sex != nil {
		d.sex = sex.Answer
	}
	return d
}

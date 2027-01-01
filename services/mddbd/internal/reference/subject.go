package reference

import (
	"math"
	"strconv"
	"strings"

	"mddb/internal/bodycomp/measured"
)

// The values of Subject.Sex.
const (
	SexFemale = "F"
	SexMale   = "M"
)

// Subject is what is known about the patient at the date of the scan. What is
// not known is nil or empty.
type Subject struct {
	// Sex is as in DICOM. Any other value than SexFemale and SexMale fits no
	// entry for one sex.
	Sex      string   `json:"sex,omitempty"`
	Age      *Age     `json:"age,omitempty"`
	HeightCm *float64 `json:"heightCm,omitempty"`
	WeightKg *float64 `json:"weightKg,omitempty"`
}

// Age is an age in whole years, or the band it lies in.
type Age struct {
	From int `json:"from"`
	// To is the last year of the band, nil for one without an end.
	To *int `json:"to,omitempty"`
}

// ParseAge reads "43", a band such as "40-44" or an open one such as "90+". nil
// is no age.
func ParseAge(text string) *Age {
	number := func(s string) (int, bool) {
		n, err := strconv.ParseUint(s, 10, 8)
		return int(n), err == nil // #nosec G115 -- eight bits
	}
	if open, ok := strings.CutSuffix(text, "+"); ok {
		if from, ok := number(open); ok {
			return &Age{From: from}
		}
		return nil
	}
	first, last, band := strings.Cut(text, "-")
	if !band {
		last = first
	}
	from, okFrom := number(first)
	to, okTo := number(last)
	if !okFrom || !okTo || to < from {
		return nil
	}
	return &Age{from, &to}
}

func (a *Age) String() string {
	switch {
	case a.To == nil:
		return strconv.Itoa(a.From) + "+"
	case *a.To == a.From:
		return strconv.Itoa(a.From)
	}
	return strconv.Itoa(a.From) + "-" + strconv.Itoa(*a.To)
}

// interval is where a covariate of the patient lies.
type interval struct{ low, high float64 }

func (i interval) middle() float64 { return (i.low + i.high) / 2 }

// covariate is the value of a covariate, or the facts it cannot be told without.
// BMI and body surface area are rounded as the groups of the studies are written.
func (s *Subject) covariate(name string) (interval, []string) {
	if name == CovariateAge {
		switch {
		case s.Age == nil:
			return interval{}, []string{FactAge}
		case s.Age.To == nil:
			return interval{float64(s.Age.From), math.Inf(1)}, nil
		}
		return interval{float64(s.Age.From), float64(*s.Age.To)}, nil
	}
	var missing []string
	need := func(v *float64, fact string) float64 {
		if v == nil || !isPositive(*v) {
			missing = append(missing, fact)
			return 0
		}
		return *v
	}
	var v float64
	switch name {
	case CovariateHeight:
		v = need(s.HeightCm, FactHeight)
	case CovariateWeight:
		v = need(s.WeightKg, FactWeight)
	default:
		height, weight := need(s.HeightCm, FactHeight), need(s.WeightKg, FactWeight)
		if missing != nil {
			break
		}
		if name == CovariateBMI {
			v = measured.Rounded(weight/(height*height/1e4), 1)
			break
		}
		v = measured.Rounded(math.Sqrt(height*weight/3600), 2) // Mosteller 1987
	}
	if missing != nil {
		return interval{}, missing
	}
	return interval{v, v}, nil
}

// The facts an entry can lack. The last two are about the scan.
const (
	FactSex      = "sex"
	FactAge      = "ageYears"
	FactHeight   = "heightCm"
	FactWeight   = "weightKg"
	FactContrast = "contrastAgent"
	FactKVp      = "kvp"
)

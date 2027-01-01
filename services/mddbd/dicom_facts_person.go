package main

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"

	"mddb/internal/reference"
)

// Which facts hold for a study: what a clinician entered before what the files
// state, and of several the one taken nearest to the scan.

// dicomUsedFact is the fact that holds for a study.
type dicomUsedFact struct {
	dicomFactValue

	Unit   string `json:"unit,omitempty"`
	Source string `json:"source"`
	// MeasuredDaysFromStudy is below 0 for one taken before the scan.
	MeasuredDaysFromStudy *int `json:"measuredDaysFromStudy,omitempty"`
	// OutsideWindow: it was taken more than the maxDays of its kind from the study.
	// Warning says so.
	OutsideWindow bool   `json:"outsideWindow,omitempty"`
	Warning       string `json:"warning,omitempty"`
	// StatedInFiles is what the files say, when it differs.
	StatedInFiles *dicomStatedValue `json:"statedInFiles,omitempty"`
}

type dicomStatedValue struct {
	Value  *float64 `json:"value,omitempty"`
	Answer string   `json:"answer,omitempty"`
}

// dicomPerson is the patient at the date of a study.
type dicomPerson struct {
	date    string
	facts   map[string]*dicomUsedFact
	ageBand string
}

func personAt(facts []dicomFactEntry, studyKey, date string) *dicomPerson {
	p := &dicomPerson{date: date, facts: map[string]*dicomUsedFact{}}
	for i := range dicomFactKinds {
		kind := &dicomFactKinds[i]
		entered, stated := p.nearest(facts, kind, dicomSourceClinician, studyKey), p.nearest(facts, kind, dicomSourceDicom, studyKey)
		if used := usedFactOf(entered, stated); used != nil {
			p.facts[kind.Fact] = used
		}
	}
	if age, known := p.age(date); known {
		p.ageBand = dicomBandOf(age)
	} else {
		p.ageBand = statedAgeBand(facts, studyKey)
	}
	return p
}

// usedFactOf chooses between what a clinician entered and what the files state, each
// nil when there is none.
func usedFactOf(entered, stated *dicomUsedFact) *dicomUsedFact {
	switch {
	case entered == nil || entered.OutsideWindow && stated != nil && !stated.OutsideWindow:
		// What the files say near the study is better than an old entry.
		return stated
	case stated != nil && (entered.Answer != stated.Answer || !reflect.DeepEqual(entered.Value, stated.Value)):
		entered.StatedInFiles = &dicomStatedValue{stated.Value, stated.Answer}
	}
	return entered
}

// statedAgeBand is the age band in the files of a study, empty without one.
func statedAgeBand(facts []dicomFactEntry, studyKey string) (band string) {
	for i := range facts {
		if facts[i].Fact == dicomMetaPatientAgeBand && facts[i].StudyKey == studyKey {
			band = facts[i].Answer
		}
	}
	return band
}

// nearest picks the entry of one source taken nearest to the study. One outside the
// window of its kind is taken when there is no other, with a warning. nil is none, or
// only one that cannot be dated.
func (p *dicomPerson) nearest(facts []dicomFactEntry, kind *dicomFactKind, source, studyKey string) *dicomUsedFact {
	var best *dicomUsedFact
	nearest := math.MaxInt
	for i := range facts {
		f := &facts[i]
		if f.Fact != kind.Fact || f.Source != source {
			continue
		}
		days, limit := daysBetween(p.date, f.Date), p.maxDays(kind, f.Date)
		apart, usable := daysApart(days, f.StudyKey == studyKey && studyKey != "", kind.Dated && limit > 0)
		if !usable || best != nil && apart >= nearest {
			continue
		}
		best, nearest = &dicomUsedFact{dicomFactValue: f.dicomFactValue, Unit: kind.Unit, Source: source}, apart
		if kind.Dated {
			best.MeasuredDaysFromStudy = days
			best.warn(kind, apart, limit)
		}
	}
	if best != nil && !kind.Dated {
		best.Date = "" // that of the study whose files state it
	}
	return best
}

// daysApart is how far an entry lies from the study, given the days between them or
// nil. ownStudy: it is about that very study. needsDate: an entry that cannot be dated
// is not usable.
func daysApart(days *int, ownStudy, needsDate bool) (apart int, usable bool) {
	switch {
	case ownStudy:
		return 0, true
	case days != nil:
		return max(*days, -*days), true
	}
	return math.MaxInt - 1, !needsDate // the date of one of them is not known
}

// warn marks a value taken too far from the study to be used unseen.
func (f *dicomUsedFact) warn(kind *dicomFactKind, apart, limit int) {
	if limit == 0 || apart <= limit {
		return
	}
	f.OutsideWindow = true
	f.Warning = fmt.Sprintf("The %s was taken %d days from the study. Beyond %d days it may no longer be right, and neither may what is calculated from it.",
		strings.ToLower(kind.Question), apart, limit)
}

// warnings are those of the facts, for an answer that has a list of its limits.
func (p *dicomPerson) warnings() (out []string) {
	for _, f := range p.used() {
		if f.Warning != "" {
			out = append(out, f.Warning)
		}
	}
	return out
}

// maxDays is how far from the study an entry holds without a warning, 0 for any time.
// The height of an adult holds at any date.
func (p *dicomPerson) maxDays(kind *dicomFactKind, taken string) int {
	if kind.Fact == dicomMetaPatientHeight {
		if age, known := p.age(min(taken, p.date)); known && age < dicomAdultAge {
			return dicomFactNearDays
		}
	}
	return kind.MaxDays
}

// age is the age in years on a date, from the year of birth: the patient is that
// old, or one year younger before the birthday.
func (p *dicomPerson) age(date string) (years int, known bool) {
	born := p.facts[dicomFactBirthYear]
	day, err := time.Parse(time.DateOnly, date)
	if born == nil || err != nil {
		return 0, false
	}
	years = day.Year() - int(*born.Value)
	return years, years >= 0
}

func (p *dicomPerson) number(fact string) *float64 {
	if f := p.facts[fact]; f != nil {
		return f.Value
	}
	return nil
}

// used are the facts in the order of dicomFactKinds.
func (p *dicomPerson) used() []dicomUsedFact {
	out := []dicomUsedFact{}
	for i := range dicomFactKinds {
		if f := p.facts[dicomFactKinds[i].Fact]; f != nil {
			out = append(out, *f)
		}
	}
	return out
}

// dicomFactsNeeded says what to ask before a report is made.
type dicomFactsNeeded struct {
	Collection string            `json:"collection"`
	SubjectID  string            `json:"subjectId"`
	Needed     []dicomFactNeeded `json:"needed"`
	// OfScan are the facts the latest scan does not state and reference values wait
	// for. Nobody is asked for them.
	OfScan []reference.Need `json:"ofScan,omitempty"`
}

type dicomFactNeeded struct {
	dicomFactKind

	// Unlocks are the values of a report that cannot be calculated without it.
	Unlocks []string `json:"unlocks"`
	// References are the published reference values that wait for it, for what was
	// measured in the latest study.
	References []string `json:"references,omitempty"`
	// Studies are those without an entry inside the window, for a dated fact.
	Studies []dicomFactStudy `json:"studies,omitempty"`
}

type dicomFactStudy struct {
	Key       string `json:"key"`
	StudyDate string `json:"studyDate,omitempty"`
}

func (s *Server) dicomFactsNeeded(ctx context.Context, q *dicomFactsNeededRequest) (*dicomFactsNeeded, error) {
	studies, err := s.subjectStudies(ctx, q.Collection, q.SubjectID)
	if err != nil {
		return nil, err
	}
	facts, err := s.factsOf(q.Collection, q.SubjectID, studies)
	if err != nil {
		return nil, err
	}
	out := &dicomFactsNeeded{Collection: q.Collection, SubjectID: q.SubjectID, Needed: []dicomFactNeeded{}}
	latest := &studies[len(studies)-1]
	waiting, ofScan, err := s.referencesWaiting(ctx, q.Collection, latest, personAt(facts, latest.Key, dicomMeta(latest.Meta).text(dicomMetaStudyDate)))
	if err != nil {
		return nil, err
	}
	out.OfScan = ofScan
	for i := range dicomFactKinds {
		need := dicomFactNeeded{dicomFactKind: dicomFactKinds[i], Unlocks: unlockedBy(dicomFactKinds[i].Fact), References: waiting[dicomFactKinds[i].Fact]}
		for j := range studies {
			date := dicomMeta(studies[j].Meta).text(dicomMetaStudyDate)
			if have := personAt(facts, studies[j].Key, date).facts[need.Fact]; have == nil || have.OutsideWindow {
				need.Studies = append(need.Studies, dicomFactStudy{studies[j].Key, date})
			}
		}
		if len(need.Studies) == 0 || need.Optional {
			continue
		}
		if !need.Dated {
			need.Studies = nil
		}
		out.Needed = append(out.Needed, need)
	}
	return out, nil
}

package main

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"mddb/internal/bodycomp/measured"
	json "mddb/internal/jsonx"
	"mddb/internal/reference"
	"mddb/internal/stats"
	"mddb/internal/storage"
)

// Published reference values beside the measurements of the module (package
// reference): what is asked for, who the patient is, and the comparison. The
// measurements it is made for are in dicom_reference_measures.go.

// dicomReferenceChoice is the option references of a request: false for none, a
// list of ids of entries or studies for those, true or nothing for all.
type dicomReferenceChoice struct {
	off  bool
	only []string
	// personHidden: the answer goes to a client that may not have facts about the
	// patient. They are then not looked up, so that no result can tell them.
	personHidden bool
	// deidentify: the answer has the age only as a band, and rounded sizes. The
	// comparison uses these, so that its numbers do not tell the exact ones.
	deidentify bool
}

func (c *dicomReferenceChoice) UnmarshalJSON(data []byte) error {
	var on bool
	if json.Unmarshal(data, &on) == nil {
		c.off, c.only = !on, nil
		return nil
	}
	var only []string
	if err := json.Unmarshal(data, &only); err != nil {
		return errors.New("references must be true, false or a list of ids")
	}
	c.off, c.only = only != nil && len(only) == 0, only
	return nil
}

// queryReferences reads the choice of a GET request: true, false or ids with
// commas between them.
func queryReferences(value string) (c dicomReferenceChoice) {
	switch value {
	case "", "true":
	case "false":
		c.off = true
	default:
		c.only = strings.Split(value, ",")
	}
	return c
}

// dicomReferences holds the measurements of one patient against the table. A nil
// one was not asked for and has no results.
type dicomReferences struct {
	table   []reference.Entry
	choice  dicomReferenceChoice
	subject reference.Subject
	old     []dicomOldFact
}

// dicomScanFacts are what the reference values need to know about a scan, nil for
// what it does not state.
type dicomScanFacts struct {
	contrast *bool
	kvp      *float64
}

func newDicomScanFacts(m dicomMeta) dicomScanFacts {
	return dicomScanFacts{statedYes(m.yesNo(dicomMetaContrast)), m.number(dicomMetaKvp)}
}

// statedYes is nil unless the text is yes or no.
func statedYes(text string) *bool {
	switch text {
	case "yes":
		return new(true)
	case "no":
		return new(false)
	}
	return nil
}

// checkReferences refuses ids the table does not have.
func (s *Server) checkReferences(c *dicomReferenceChoice) error {
	for _, id := range c.only {
		if !slices.ContainsFunc(s.Dicom.referenceEntries(), func(e reference.Entry) bool { return e.ID == id || e.Study.ID == id }) {
			return dicomInvalid("references: the table has no entry and no study with one of these ids")
		}
	}
	return nil
}

// newReferences prepares the comparison for the patient at a study. person is
// asked only when the client may have what it says.
func (s *Server) newReferences(c dicomReferenceChoice, person func() (*dicomPerson, error)) (*dicomReferences, error) {
	if err := s.checkReferences(&c); err != nil || c.off {
		return nil, err
	}
	r := &dicomReferences{table: s.Dicom.referenceEntries(), choice: c}
	if c.personHidden {
		return r, nil
	}
	p, err := person()
	if err == nil {
		r.subject = p.referenceSubject(c.deidentify)
		r.old = p.outsideWindow()
	}
	return r, err
}

// referencesOf prepares the comparison for a series.
func (s *Server) referencesOf(ctx context.Context, collection, seriesKey string, c dicomReferenceChoice) (*dicomReferences, error) {
	return s.newReferences(c, func() (*dicomPerson, error) { return s.personOfSeries(ctx, collection, seriesKey) })
}

// personOfStudy is the patient at the date of a study.
func (s *Server) personOfStudy(collection string, study *storage.Doc) (*dicomPerson, error) {
	m, facts := dicomMeta(study.Meta), factsInFiles(study)
	if subject := m.text(dicomMetaSubjectID); subject != "" {
		studies, err := s.dicomDocsByMeta(collection, dicomKindStudy, dicomSubjectFilter(subject, "", ""))
		if err != nil {
			return nil, errDicomDocumentRead
		}
		if facts, err = s.factsOf(collection, subject, studies); err != nil {
			return nil, err
		}
	}
	return personAt(facts, study.Key, m.text(dicomMetaStudyDate)), nil
}

// personOfSeries is the patient at the date of the study of a series. Of a series
// whose study is gone nothing is known.
func (s *Server) personOfSeries(ctx context.Context, collection, seriesKey string) (*dicomPerson, error) {
	series, err := s.loadDicomSeriesDoc(ctx, collection, seriesKey)
	if err != nil {
		return nil, err
	}
	study, err := s.loadDicomStudyDoc(ctx, collection, first(series.Meta[metaParent]))
	if errors.Is(err, errDicomNoStudy) {
		return personAt(nil, "", ""), nil
	}
	if err != nil {
		return nil, err
	}
	return s.personOfStudy(collection, study)
}

// ageRange is the age at the scan: from a year of birth two ages, as the birthday is
// not known, else the stored band. nil is no age.
func (p *dicomPerson) ageRange(bandOnly bool) *reference.Age {
	if years, known := p.age(p.date); known && !bandOnly {
		return &reference.Age{From: max(years-1, 0), To: &years}
	}
	return reference.ParseAge(p.ageBand)
}

func (p *dicomPerson) referenceSubject(deidentify bool) reference.Subject {
	weight, height := p.number(dicomMetaPatientWeight), p.number(dicomMetaPatientHeight)
	if deidentify {
		weight, height = coarseSize(dicomMetaPatientWeight, weight), coarseSize(dicomMetaPatientHeight, height)
	}
	s := reference.Subject{Age: p.ageRange(deidentify), WeightKg: weight}
	if sex := p.facts[dicomMetaPatientSex]; sex != nil {
		s.Sex = sex.Answer
	}
	if height != nil {
		s.HeightCm = new(roundTo(*height*100, 1)) // stated in metres
	}
	return s
}

func (r *dicomReferences) options(scan dicomScanFacts) reference.Options {
	return reference.Options{Table: r.table, Only: r.choice.only, ContrastAgent: scan.contrast, KVp: scan.kvp}
}

// of holds measurements against the table. One the table has nothing for is left
// out.
func (r *dicomReferences) of(scan dicomScanFacts, list []reference.Measurement) (out []reference.Assessment) {
	if r == nil {
		return nil
	}
	for _, m := range list {
		a := reference.Assess(m, r.subject, r.options(scan))
		if len(a.Results) == 0 {
			continue
		}
		if r.choice.personHidden {
			hidePerson(&a)
		}
		r.warn(&a, scan)
		out = append(out, a)
	}
	return out
}

// dicomFactsWithheld takes the place of the facts a client may not have. It is said
// whether or not they are known.
const dicomFactsWithheld = "needs patient facts not available to this client"

// hidePerson says that facts are withheld in place of saying that they are missing.
// Every entry needs the age, so none has a result without the facts.
func hidePerson(a *reference.Assessment) {
	for i := range a.Results {
		r := &a.Results[i]
		// The last reasons are those for the missing facts, in their order.
		reasons, facts := r.Reasons[:len(r.Reasons)-len(r.MissingFacts)], []string{}
		unknown := r.Reasons[len(reasons):]
		reasons = slices.Clone(reasons)
		for n, fact := range r.MissingFacts {
			if fact == reference.FactContrast || fact == reference.FactKVp {
				reasons, facts = append(reasons, unknown[n]), append(facts, fact)
			}
		}
		if len(facts) < len(r.MissingFacts) {
			reasons = append(reasons, dicomFactsWithheld)
		}
		r.Reasons, r.MissingFacts = reasons, facts
	}
}

// referenceValue is a value with the interval of its error; without one the
// comparison is refused.
func referenceValue(value float64, u *stats.Uncertainty) measured.Value {
	v := measured.Value{Value: value, Uncertainty: measured.Interval{Sources: []measured.Source{}}}
	if u == nil {
		return v
	}
	v.Uncertainty.Low, v.Uncertainty.High = roundTo(value-u.PlusMinus, 3), roundTo(value+u.PlusMinus, 3)
	if u.Interval != nil {
		v.Uncertainty.Low, v.Uncertainty.High = min(u.Interval.Low, value), max(u.Interval.High, value)
	}
	for _, t := range u.Basis {
		v.Uncertainty.Sources = append(v.Uncertainty.Sources, measured.Even(cmp.Or(dicomErrorLabels[t.Source], t.Source), t.PlusMinus))
	}
	return v
}

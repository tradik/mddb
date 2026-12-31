package hypotheses

import (
	"fmt"
	"strings"
)

// words are the strings of a rendered result in one language. The names, hints
// and sources come from the table of scenarios.
type words struct {
	title, applies, reasons, years, explanations, inputs, sources, influence, missing, notes    string
	notUsed, noValue, value, end, assumedShare, factor, unused, study, moved, statement, method string
	class                                                                                       map[string]string
}

func wordsOf(lang string) words {
	switch lang {
	default: // further languages go here
		return words{
			title: "Explanations compared: %s\n", applies: "The scenario does not fit the inputs.\n", reasons: "Reasons",
			years: "Time from the treatment to the last scan: %.2f years\n", explanations: "Explanations",
			inputs: "Inputs", sources: "Sources", influence: "How far each input moves the result", missing: "Inputs still to be entered", notes: "Notes",
			notUsed: "not used", noValue: "no single value (range %s to %s %%; %s)", value: "%s %% (range %s to %s %%; %s)",
			end:          "from %s %% to %s %% for \"%s\" over the range %s to %s %% of this input (%s)",
			assumedShare: "Assumed inputs account for %s %% of the spread (squares of the changes when one input at a time moves through its range)\n",
			factor:       "%s: %s. Basis: %s.", unused: "%s: %s.",
			study:     "%s %s %s %d;%s:%s. doi:%s. %d patients. Checked against: %s. Population: %s Counted: %s",
			moved:     "%s: %s",
			statement: Statement, method: Method,
			class: map[string]string{ClassPublished: "published", ClassMeasured: "measured", ClassAssumed: "assumed"},
		}
	}
}

// RenderText writes a result as plain text. An unknown language gives English.
func RenderText(r Result, lang string) string {
	w := wordsOf(lang)
	var b strings.Builder
	fmt.Fprintf(&b, w.title, r.Name)
	list := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("\n" + title + "\n")
		for _, l := range lines {
			b.WriteString("- " + l + "\n")
		}
	}
	if r.Status == StatusNotApplicable {
		b.WriteString(w.applies)
		list(w.reasons, r.Reasons)
		b.WriteString("\n" + w.statement + "\n")
		return b.String()
	}
	fmt.Fprintf(&b, w.years, r.YearsSinceTreatment)
	var explained, inputs, missing, sources, influence []string
	for _, h := range r.Hypotheses {
		explained = append(explained, h.Name+": "+w.share(h.Share, h.Classes))
	}
	absent := map[string]bool{}
	for _, id := range r.Missing {
		absent[id] = true
	}
	for _, f := range r.Factors {
		switch {
		case absent[f.ID]:
			missing = append(missing, fmt.Sprintf(w.unused, f.Name, f.hint()))
		case !f.Used:
			inputs = append(inputs, fmt.Sprintf(w.unused, f.Name, w.notUsed))
		default:
			inputs = append(inputs, fmt.Sprintf(w.factor, f.Name, w.share(f.Share, []string{f.Class}), f.Basis))
		}
		for _, s := range f.Studies {
			sources = append(sources, w.source(s))
		}
	}
	for _, i := range r.Sensitivity {
		influence = append(influence, fmt.Sprintf(w.moved, i.Name, w.mostMoved(i, r.Hypotheses)))
	}
	list(w.explanations, explained)
	list(w.missing, missing)
	list(w.inputs, inputs)
	list(w.influence, influence)
	if r.AssumedShare != nil {
		fmt.Fprintf(&b, w.assumedShare, percent(*r.AssumedShare))
	}
	list(w.sources, sources)
	list(w.notes, r.Notes)
	b.WriteString("\n" + w.method + "\n" + w.statement + "\n")
	return b.String()
}

// hint is what to enter, or why a published factor needs it.
func (f *FactorValue) hint() string {
	return strings.TrimSuffix(strings.TrimSpace(f.Basis+". "+f.Hint), ".")
}

func percent(v float64) string { return fmt.Sprintf("%.1f", 100*v) }

func (w *words) share(s Share, classes []string) string {
	names := make([]string, len(classes))
	for i, c := range classes {
		names[i] = w.class[c]
	}
	from := strings.Join(names, ", ")
	if s.Value == nil {
		return fmt.Sprintf(w.noValue, percent(s.Low), percent(s.High), from)
	}
	return fmt.Sprintf(w.value, percent(*s.Value), percent(s.Low), percent(s.High), from)
}

// mostMoved names the explanation an input moves most.
func (w *words) mostMoved(i Influence, all []Posterior) string {
	most := 0
	far := func(h int) float64 { return max(i.AtHigh[h]-i.AtLow[h], i.AtLow[h]-i.AtHigh[h]) }
	for h := range all {
		if far(h) > far(most) {
			most = h
		}
	}
	return fmt.Sprintf(w.end, percent(i.AtLow[most]), percent(i.AtHigh[most]), all[most].Name, percent(i.Low), percent(i.High), w.class[i.Class])
}

func (w *words) source(s Study) string {
	c := s.Citation
	text := fmt.Sprintf(w.study, c.Authors+".", sentence(c.Title), c.Journal, c.Year, c.Volume, c.Pages, c.DOI, s.Patients, s.CheckedAgainst, s.Population, s.Outcome)
	return strings.TrimSpace(text + " " + s.Derivation)
}

func sentence(title string) string {
	if strings.HasSuffix(title, "?") {
		return title
	}
	return title + "."
}

package reference

import (
	"fmt"
	"strconv"
	"strings"

	"mddb/internal/bodycomp/measured"
)

// perHeight ends the unit of a value divided by the square of the height.
const perHeight = "/m²"

// RenderText writes an assessment as plain text for a report. The same assessment
// always gives the same text. An unknown language gives English.
func RenderText(a Assessment, lang string) string {
	w := wordsOf(lang)
	var b strings.Builder
	unit := ""
	if len(a.Results) > 0 {
		unit = strings.TrimSuffix(a.Results[0].Unit, perHeight)
	}
	fmt.Fprintf(&b, w.value, wordFor(w.measurements, a.Measurement.Name), wordFor(w.places, a.Measurement.Place), w.amount(&a.Measurement.Value, unit))
	for i := range a.Results {
		r := &a.Results[i]
		if !r.Applicable {
			b.WriteString("- " + fmt.Sprintf(w.notApplicable, shortName(&r.Study), strings.Join(r.Reasons, "; ")) + "\n")
			continue
		}
		for n, line := range w.lines(r) {
			b.WriteString([]string{"- ", "  "}[min(n, 1)] + line + "\n")
		}
	}
	if len(a.Results) == 0 {
		b.WriteString(w.none)
	}
	if g := a.Agreement; g != nil {
		fmt.Fprintf(&b, w.agreement, g.Studies, w.rank(g.Lowest), w.rank(g.Highest))
		if g.Differ {
			b.WriteString(w.differ)
		}
		b.WriteString("\n")
	}
	if a.Warning != "" {
		b.WriteString(a.Warning + "\n")
	}
	b.WriteString(w.statement + "\n")
	return b.String()
}

// lines describe an entry that applies.
func (w *words) lines(r *Result) []string {
	form := w.group
	if r.Percentile == nil && r.Expected == nil {
		form = w.groupAlone
	}
	first := fmt.Sprintf(form, w.members(r), r.Study.Population.Country)
	if r.Percentile != nil {
		p := r.Percentile
		first += " " + fmt.Sprintf(w.percentile, w.at(p.Value), w.rank(p.Low), w.rank(p.High))
	}
	if r.Expected != nil {
		first += "; " + fmt.Sprintf(w.expected, spanText(r.Expected), r.Unit)
	}
	out := []string{first + "."}
	if r.Compared != nil && strings.HasSuffix(r.Unit, perHeight) {
		out[0] = w.amount(r.Compared, r.Unit) + ". " + out[0]
	}
	if r.Range != nil {
		out = append(out, fmt.Sprintf(w.within, w.rangeText(r.Range, r.Unit))+", "+w.certain(r.Range.BeyondMeasurementError)+".")
	}
	for i := range r.CutOffs {
		c := &r.CutOffs[i]
		out = append(out, fmt.Sprintf(w.cutOff, w.sides[c.Side], c.Value, r.Unit, shortName(&r.Study))+", "+w.certain(c.BeyondMeasurementError)+
			" ("+fmt.Sprintf(w.atCutOff, c.DerivedAgainst, w.sides[c.Marks])+").")
	}
	s := &r.Study
	c := &s.Citation
	out = append(out, fmt.Sprintf(w.source, c.Authors, c.Journal, c.Year, c.Volume, c.Pages, c.DOI, w.sides[s.CheckedAgainst], s.Population.Country, s.Population.N, s.Population.Description),
		fmt.Sprintf(w.definition, r.Definition))
	for _, n := range r.Notes {
		out = append(out, fmt.Sprintf(w.note, n))
	}
	return out
}

func (w *words) certain(beyond bool) string {
	if beyond {
		return w.clear
	}
	return w.overlap
}

// members says who is in the group: "women, 50 to 59 years, n = 75".
func (w *words) members(r *Result) string {
	parts := []string{map[string]string{SexFemale: w.women, SexMale: w.men, "": w.both}[r.Group.Sex]}
	for i := range r.Group.Strata {
		parts = append(parts, r.Group.Strata[i].words())
	}
	if r.Group.N > 0 {
		parts = append(parts, fmt.Sprintf(w.persons, r.Group.N))
	}
	return strings.Join(parts, ", ")
}

// amount is a value with its error: "31 ± 2 cm²", or with both ends where they
// differ.
func (w *words) amount(v *measured.Value, unit string) string {
	const digits = 2
	minus, plus := measured.Rounded(v.Value-v.Uncertainty.Low, digits), measured.Rounded(v.Uncertainty.High-v.Value, digits)
	var text string
	switch {
	case v.LowerBound:
		text = fmt.Sprintf(w.least, v.Value, unit)
	case minus == plus:
		text = fmt.Sprintf(w.even, v.Value, plus, unit)
	default:
		text = fmt.Sprintf(w.uneven, v.Value, unit, v.Uncertainty.Low, v.Uncertainty.High)
	}
	return strings.Replace(strings.TrimSpace(text), "  (", " (", 1)
}

func (w *words) rangeText(r *Range, unit string) string {
	switch {
	case r.From == nil:
		return w.sides[besides(r.Side, SideBelow)] + " " + fmt.Sprintf(w.beyondTo, ordinal(*r.ToPercent), *r.To, unit)
	case r.To == nil:
		return w.sides[besides(r.Side, SideAbove)] + " " + fmt.Sprintf(w.beyondFrom, ordinal(*r.FromPercent), *r.From, unit)
	case *r.FromPercent == central && *r.ToPercent == 100-central:
		return fmt.Sprintf(w.central, w.sides[r.Side], *r.From, *r.To, unit)
	case r.Side == SideBelow:
		return w.sides[SideBelow] + " " + fmt.Sprintf(w.beyondFrom, ordinal(*r.FromPercent), *r.From, unit)
	case r.Side == SideAbove:
		return w.sides[SideAbove] + " " + fmt.Sprintf(w.beyondTo, ordinal(*r.ToPercent), *r.To, unit)
	}
	return fmt.Sprintf(w.outer, ordinal(*r.FromPercent), ordinal(*r.ToPercent), *r.From, *r.To, unit)
}

// besides names the inner side of a range with a single end.
func besides(side, inner string) string {
	if side == SideWithin {
		return inner
	}
	return side
}

// at is a rank in a sentence, rank the bare one, in whole percentiles except at the
// ends.
func (w *words) at(r Rank) string {
	if r.Edge != "" {
		return w.rank(r)
	}
	return fmt.Sprintf(w.exactly, w.rank(r))
}

func (w *words) rank(r Rank) string {
	switch r.Edge {
	case SideBelow:
		return fmt.Sprintf(w.below, ordinal(r.Percent))
	case SideAbove:
		return fmt.Sprintf(w.above, ordinal(r.Percent))
	}
	if r.Percent >= 1 && r.Percent <= 99 {
		return ordinal(measured.Rounded(r.Percent, 0))
	}
	return ordinal(r.Percent)
}

// ordinal writes 3 as "3rd" and 97.5 as "97.5th".
func ordinal(v float64) string {
	text, suffix := strconv.FormatFloat(v, 'f', -1, 64), "th"
	if n := int(v); float64(n) == v && (n%100 < 11 || n%100 > 13) {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return text + suffix
}

func spanText(s *Span) string {
	if s.Low == *s.High {
		return strconv.FormatFloat(s.Value, 'f', -1, 64)
	}
	return fmt.Sprintf("%g (%g to %g)", s.Value, s.Low, *s.High)
}

func shortName(s *Study) string {
	first, _, more := strings.Cut(s.Citation.Authors, ",")
	if more {
		first += " et al."
	}
	return fmt.Sprintf("%s %d", first, s.Citation.Year)
}

func wordFor(table map[string]string, key string) string {
	if text := table[key]; text != "" {
		return text
	}
	return key
}

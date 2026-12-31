package hypotheses

import (
	"regexp"
	"strings"
	"testing"
)

// advice are words of a recommendation, which no text may hold.
var advice = regexp.MustCompile(`(?i)\b(recommend\w*|should|must|advis\w*|consider (a|an|the)\b|prevent\w*|prophyla\w*|drink\w*|diet\w*|perform|refer|surgery|urologist|in practice|next step)\b`)

func texts(t *testing.T) []string {
	t.Helper()
	between := followed(Sighting{Date: "2024-01-01", State: StateNotRaised})
	set := entered()
	set.Factors["seenIfPresent"] = about(0.8, 0.5, 0.9)
	s := Scenarios()[0]
	late := followed()
	late.Sightings[len(late.Sightings)-1].Date = "2033-01-01"
	return []string{
		RenderText(*evaluated(t, s, followed(), entered()), "en"),
		RenderText(*evaluated(t, s, between, set), "xx"),
		RenderText(*evaluated(t, s, between, Settings{}), ""),
		RenderText(*evaluated(t, s, late, entered()), "en"),
	}
}

func TestRenderText(t *testing.T) {
	for _, text := range texts(t) {
		if found := advice.FindString(text); found != "" {
			t.Errorf("%q in\n%s", found, text)
		}
		if !strings.Contains(text, Statement) || !strings.Contains(text, "10.1159/000020093") && !strings.Contains(text, "published rates cover") {
			t.Errorf("no statement or source in\n%s", text)
		}
		for line := range strings.Lines(text) {
			// The sources print their numbers as published, with their patients.
			if !strings.Contains(line, "%") || strings.Contains(line, "doi:") || strings.HasPrefix(line, "Assumed inputs account") {
				continue
			}
			if !strings.Contains(line, "range") || !regexp.MustCompile(`published\)|measured\)|assumed\)`).MatchString(line) {
				t.Errorf("a number without its range and class: %s", line)
			}
		}
	}
}

func TestRenderedInputs(t *testing.T) {
	all := texts(t)
	if !strings.Contains(all[0], "not used") || strings.Contains(all[0], "still to be entered") || !strings.Contains(all[0], "How far each input") {
		t.Error(all[0])
	}
	if !strings.Contains(all[2], "Inputs still to be entered") || !strings.Contains(all[2], "no single value") || strings.Contains(all[2], "How far each input") {
		t.Error(all[2])
	}
	if texts(t)[1] != all[1] {
		t.Error("two texts differ")
	}
}

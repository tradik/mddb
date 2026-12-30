package fts

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// Letters whose lowercase form takes a different number of bytes: "Ⱥ" grows
// from two to three, "K" (the Kelvin sign) shrinks from three to one.
const (
	growingLetter   = "\u023a"
	shrinkingLetter = "\u212a"
)

func TestExtractHighlights_LowercaseChangesLength(t *testing.T) {
	cases := map[string]string{
		"grows past the end": strings.Repeat(growingLetter, 40) + " needle",
		"shrinks":            strings.Repeat(shrinkingLetter, 40) + " needle and more",
		"both":               growingLetter + " " + shrinkingLetter + " " + growingLetter + " needle",
		"invalid byte":       "\xff\xfe broken needle",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			hl := ExtractHighlights(content, []string{"needle"}, HighlightOptions{FragmentSize: 400})
			if len(hl) != 1 {
				t.Fatalf("got %d highlights, want 1", len(hl))
			}
			if !strings.Contains(hl[0].Fragment, "<mark>needle</mark>") {
				t.Errorf("the match is not what is marked: %q", hl[0].Fragment)
			}
			if hl[0].StartOffset != 0 || hl[0].EndOffset != len(content) {
				t.Errorf("offsets %d..%d, want 0..%d", hl[0].StartOffset, hl[0].EndOffset, len(content))
			}
		})
	}
}

func TestExtractHighlights_MarksOriginalSpelling(t *testing.T) {
	content := "see " + growingLetter + "BC here"
	hl := ExtractHighlights(content, []string{strings.ToLower(growingLetter + "BC")}, HighlightOptions{})
	if len(hl) != 1 || hl[0].Fragment != "see <mark>"+growingLetter+"BC</mark> here" {
		t.Fatalf("got %+v", hl)
	}
}

func TestExtractHighlights_FragmentsAreValidUTF8(t *testing.T) {
	texts := map[string]string{
		"polish":   strings.Repeat("zażółć gęślą jaźń ", 20) + "needle" + strings.Repeat(" ćma źdźbło łąka", 20),
		"cyrillic": strings.Repeat("полнотекстовый поиск ", 20) + "needle" + strings.Repeat(" быстрый индекс", 20),
		"no space": strings.Repeat("検索", 80) + "。needle。" + strings.Repeat("検索", 80),
	}
	for name, content := range texts {
		for size := 10; size < 90; size++ {
			for _, h := range ExtractHighlights(content, []string{"needle"}, HighlightOptions{FragmentSize: size}) {
				if !utf8.ValidString(h.Fragment) || !utf8.ValidString(content[h.StartOffset:h.EndOffset]) {
					t.Fatalf("%s, fragment size %d: a letter was cut in half: %q", name, size, h.Fragment)
				}
				if !strings.Contains(h.Fragment, "<mark>needle</mark>") {
					t.Fatalf("%s, fragment size %d: match missing from %q", name, size, h.Fragment)
				}
			}
		}
	}
}

func TestFindTermHits_NonASCIIWordBoundary(t *testing.T) {
	cases := []struct {
		content, term string
		want          []int
	}{
		{"łąka", "ka", nil},
		{"кот и скот", "кот", []int{0}},
		{"może morze", "mo", nil},
		{"był żółw", "żółw", []int{5}},
		{"(żółw)", "żółw", []int{1}},
	}
	for _, c := range cases {
		var got []int
		for _, h := range findTermHits(c.content, []string{c.term}, nil) {
			got = append(got, h.start)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q in %q: hits at %v, want %v", c.term, c.content, got, c.want)
		}
	}
}

func TestExtractHighlights_OverlappingTermsMarkedOnce(t *testing.T) {
	hl := ExtractHighlights("the hero-banner rule", []string{"hero-banner", "banner"}, HighlightOptions{})
	if len(hl) != 1 || hl[0].Fragment != "the <mark>hero-banner</mark> rule" {
		t.Fatalf("got %+v", hl)
	}
}

func TestExtractHighlights_ClusterWiderThanFragment(t *testing.T) {
	hl := ExtractHighlights("x needle, needle, needle y", []string{"needle"}, HighlightOptions{FragmentSize: 8})
	want := "…<mark>needle</mark>, <mark>needle</mark>, <mark>needle</mark>…"
	if len(hl) != 1 || hl[0].Fragment != want {
		t.Fatalf("got %+v, want %q", hl, want)
	}
}

func TestSnap_LongWordIsCutBetweenLetters(t *testing.T) {
	// One word longer than the walk to a word boundary: the cut stays where
	// it was asked for, moved off the middle of a letter.
	word := strings.Repeat("ż", 200)
	if got := snapLeft(word, 101); got != 102 {
		t.Errorf("snapLeft = %d, want 102", got)
	}
	if got := snapRight(word, 301); got != 300 {
		t.Errorf("snapRight = %d, want 300", got)
	}
}

func TestHighlightHelpers_NothingToShow(t *testing.T) {
	if got := clusterHits(nil, 10); got != nil {
		t.Errorf("clusterHits(nil) = %v, want nil", got)
	}
	// A hit past the end of the fragment is left out of it.
	hits := []termHit{{term: "b", start: 4, end: 5}}
	if got := buildFragment("a . b", 0, 3, hits, normalizedOptions(HighlightOptions{})); got != "a .…" {
		t.Errorf("buildFragment = %q", got)
	}
}

package fts

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// --- Defaults ---

// These live as constants so the handler and the public extractor share
// the same values. Tuned for typical markdown body text: 150 chars is
// roughly two printed lines, 3 fragments fits a compact search card.
const (
	defaultHighlightFragmentSize = 150
	defaultHighlightMaxFragments = 3
	defaultHighlightTag          = "<mark>"
)

// Highlight is one snippet of text extracted around a search hit. Offsets
// are byte positions into the original document content — clients that
// need to do further markup on the same bytes (e.g. re-tokenize to apply
// syntax colors) can map directly without re-searching.
type Highlight struct {
	Fragment     string   `json:"fragment"`
	MatchedTerms []string `json:"matchedTerms,omitempty"`
	StartOffset  int      `json:"startOffset"`
	EndOffset    int      `json:"endOffset"`
	// StartLine and EndLine are 1-based and inclusive, derived from the byte
	// offsets above (CODE-002). They are what makes a result actionable for
	// code: "css/style.css lines 41-58" is a neighbourhood an agent can edit,
	// where a document name alone means reading the file to find the place.
	StartLine int `json:"startLine"`
	EndLine   int `json:"endLine"`
}

// HighlightOptions tunes the extractor. A zero value produces the same
// output as calling with all defaults — callers can set just the fields
// they care about.
type HighlightOptions struct {
	MaxFragments int    // per-document fragment cap (default 3)
	FragmentSize int    // approximate char count per fragment (default 150)
	OpenTag      string // e.g. "<mark>" (default "<mark>")
	CloseTag     string // derived from OpenTag when empty ("<x>" → "</x>")
	// Stemmer is the one the query was tokenized with. The matched terms of
	// a result are stems ("needl"), which occur in no document as written;
	// with it, a word is marked when its stem is a matched term. Nil marks
	// only words equal to a term.
	Stemmer Stemmer
}

// normalizedOptions fills in defaults and derives the close tag when the
// caller supplied only an open tag. Returns a copy so we never mutate
// caller state.
func normalizedOptions(opts HighlightOptions) HighlightOptions {
	if opts.MaxFragments <= 0 {
		opts.MaxFragments = defaultHighlightMaxFragments
	}
	if opts.FragmentSize <= 0 {
		opts.FragmentSize = defaultHighlightFragmentSize
	}
	if opts.OpenTag == "" {
		opts.OpenTag = defaultHighlightTag
	}
	if opts.CloseTag == "" {
		opts.CloseTag = deriveCloseTag(opts.OpenTag)
	}
	return opts
}

// deriveCloseTag converts "<mark>" → "</mark>", "**" → "**",
// "[h]" → "[/h]" etc. Recognizes the common HTML-style pattern and
// otherwise mirrors the input (covering markdown bolding and wrapping
// delimiters with no separate close).
func deriveCloseTag(openTag string) string {
	if len(openTag) < 2 || openTag[0] != '<' || openTag[len(openTag)-1] != '>' {
		return openTag
	}
	inner := openTag[1 : len(openTag)-1]
	if space := strings.IndexByte(inner, ' '); space > 0 {
		inner = inner[:space] // strip attributes like <mark class="x">
	}
	return "</" + inner + ">"
}

// --- Public extractor ---

// ExtractHighlights finds up to MaxFragments snippets of `content` where
// any of `terms` occurs, wraps each match with OpenTag/CloseTag, and
// returns the fragments. Matching is case-insensitive on Unicode word
// boundaries — so "run" matches "Run" and "RUN" but not the "run" inside
// "runner". Works uniformly for every FTS mode because it only needs the
// raw content plus the matched-term list.
//
// Fragment selection strategy:
//  1. Find every hit's char offset in the content.
//  2. Merge hits whose surrounding windows would overlap.
//  3. Sort merged clusters by hit count, keep the top MaxFragments.
//  4. Trim each cluster to at most FragmentSize bytes, snap to word
//     boundaries, wrap matches, emit.
func ExtractHighlights(content string, terms []string, opts HighlightOptions) []Highlight {
	opts = normalizedOptions(opts)
	if content == "" || len(terms) == 0 {
		return nil
	}
	hits := findTermHits(content, terms, opts.Stemmer)
	if len(hits) == 0 {
		return nil
	}
	clusters := clusterHits(hits, opts.FragmentSize)
	// Rank clusters: more hits first so the most informative snippet shows.
	// Ties are broken by earliest offset so repeated calls are deterministic.
	sort.Slice(clusters, func(i, j int) bool {
		if len(clusters[i]) != len(clusters[j]) {
			return len(clusters[i]) > len(clusters[j])
		}
		return clusters[i][0].start < clusters[j][0].start
	})
	if len(clusters) > opts.MaxFragments {
		clusters = clusters[:opts.MaxFragments]
	}
	// Built once for the document and shared by every fragment: the scan is
	// linear in the content, the lookups logarithmic.
	lines := NewLineIndex(content)

	out := make([]Highlight, 0, len(clusters))
	for _, cluster := range clusters {
		h := renderFragment(content, cluster, opts)
		h.StartLine, h.EndLine = lines.Range(h.StartOffset, h.EndOffset)
		out = append(out, h)
	}
	// Re-sort fragments by document order so UIs can display them in reading
	// flow rather than by relevance rank.
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartOffset < out[j].StartOffset
	})
	return out
}

// --- Hit detection ---

// termHit is a single occurrence of one query term in the content. Both
// offsets are byte positions in the original content and fall between
// characters, never inside one.
type termHit struct {
	term  string
	start int
	end   int
}

// findTermHits collects every occurrence of a matched term in content, in
// document order. A term occurs where it stands as a whole word, and where a
// word's stem is the term. Matching is case-insensitive; offsets refer to the
// original byte positions.
func findTermHits(content string, terms []string, stemmer Stemmer) []termHit {
	folded := foldContent(content)
	wanted := highlightTerms(terms)
	// One hit per start offset: a word equal to its own stem is found by
	// both passes.
	byStart := make(map[int]termHit)
	for term := range wanted {
		addLiteralHits(byStart, folded, term)
	}
	if stemmer != nil {
		addStemHits(byStart, folded, wanted, stemmer)
	}
	hits := make([]termHit, 0, len(byStart))
	for _, h := range byStart {
		hits = append(hits, h)
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].start < hits[j].start })
	return hits
}

// highlightTerms reduces a result's matched terms to the set of terms to
// look for. A fuzzy match is labelled "query~indexed" and an expansion
// "~indexed": the document holds the indexed term, so that is the one to
// mark; the query's own spelling is kept too, for an exact match elsewhere.
func highlightTerms(terms []string) map[string]struct{} {
	wanted := make(map[string]struct{}, len(terms))
	for _, label := range terms {
		// The FTS evaluator tags NOT-branch contributions with a sentinel
		// marker (see fts_query_expr.go); it is not a term.
		if label == negatedMarker {
			continue
		}
		for t := range strings.SplitSeq(label, fuzzyLabelSeparator) {
			if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
				wanted[t] = struct{}{}
			}
		}
	}
	return wanted
}

// addLiteralHits adds the places where term stands in the text as written,
// between word boundaries.
func addLiteralHits(byStart map[int]termHit, folded foldedContent, term string) {
	searchFrom := 0
	for {
		idx := strings.Index(folded.text[searchFrom:], term)
		if idx < 0 {
			return
		}
		start := searchFrom + idx
		end := start + len(term)
		if isWordBoundary(folded.text, start, end) {
			byStart[folded.origin(start)] = termHit{term: term, start: folded.origin(start), end: folded.origin(end)}
		}
		searchFrom = start + 1
	}
}

// addStemHits adds the words whose stem is a wanted term: "needles" for the
// term "needl". Words are split as the index splits them, on anything that is
// not a letter or a digit, and each distinct word is stemmed once.
func addStemHits(byStart map[int]termHit, folded foldedContent, wanted map[string]struct{}, stemmer Stemmer) {
	stems := make(map[string]string)
	text := folded.text
	wordStart := -1
	flush := func(end int) {
		if wordStart < 0 {
			return
		}
		word := text[wordStart:end]
		stem, known := stems[word]
		if !known {
			stem = stemmer.Stem(word)
			stems[word] = stem
		}
		if _, ok := wanted[stem]; ok {
			start := folded.origin(wordStart)
			byStart[start] = termHit{term: stem, start: start, end: folded.origin(end)}
		}
		wordStart = -1
	}
	for i, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if wordStart < 0 {
				wordStart = i
			}
			continue
		}
		flush(i)
	}
	flush(len(text))
}

// foldedContent is a document body in lowercase, with the way back to the
// original offsets. Lowercasing changes the encoded length of a few letters
// ("Ⱥ" takes two bytes, "ⱥ" three) and of invalid bytes, so an offset in one
// text is not always the same offset in the other.
type foldedContent struct {
	text   string
	shifts []foldShift // in text order; empty when every length was kept
}

// foldShift says that from offset at of the lowercase text on, the original
// offset is delta further.
type foldShift struct{ at, delta int }

func foldContent(content string) foldedContent {
	f := foldedContent{text: strings.ToLower(content)}
	at, delta := 0, 0
	for i, r := range content {
		if r < utf8.RuneSelf {
			at++
			continue
		}
		_, size := utf8.DecodeRuneInString(content[i:])
		lowerSize := utf8.RuneLen(unicode.ToLower(r))
		at += lowerSize
		if size != lowerSize {
			delta += size - lowerSize
			f.shifts = append(f.shifts, foldShift{at: at, delta: delta})
		}
	}
	return f
}

// origin converts an offset in the lowercase text to the original content.
func (f foldedContent) origin(offset int) int {
	i := sort.Search(len(f.shifts), func(i int) bool { return f.shifts[i].at > offset })
	if i == 0 {
		return offset
	}
	return offset + f.shifts[i-1].delta
}

// isWordBoundary returns true when a substring at [start, end) sits
// between non-alphanumeric characters (or at the text edges). Matches
// the standard "\b...\b" regex intuition without paying the regex cost.
func isWordBoundary(content string, start, end int) bool {
	return !wordCharBefore(content, start) && !wordCharAt(content, end)
}

// wordCharBefore and wordCharAt report whether the whole character that ends
// or begins at byte i is part of a word; false at the text edges.
func wordCharBefore(content string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(content[:i])
	return isWordChar(r)
}

func wordCharAt(content string, i int) bool {
	r, _ := utf8.DecodeRuneInString(content[i:])
	return isWordChar(r)
}

// isWordChar classifies letters and digits of any script, and underscore, as
// part of a word. It takes a decoded character: the bytes of a multi-byte
// letter read one at a time are not letters.
func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// --- Clustering ---

// clusterHits groups nearby hits so one fragment can show multiple
// adjacent matches rather than emitting N tiny fragments for N adjacent
// words. Two hits join the same cluster when their char-distance is
// smaller than the fragment size.
func clusterHits(hits []termHit, fragSize int) [][]termHit {
	if len(hits) == 0 {
		return nil
	}
	var out [][]termHit
	cur := []termHit{hits[0]}
	for _, h := range hits[1:] {
		if h.start-cur[len(cur)-1].end <= fragSize {
			cur = append(cur, h)
		} else {
			out = append(out, cur)
			cur = []termHit{h}
		}
	}
	out = append(out, cur)
	return out
}

// --- Rendering ---

// renderFragment slices `content` around a cluster, snaps the edges to
// word boundaries, wraps each matched span with the configured tags, and
// returns the resulting Highlight.
func renderFragment(content string, cluster []termHit, opts HighlightOptions) Highlight {
	first := cluster[0]
	last := cluster[len(cluster)-1]
	padding := (opts.FragmentSize - (last.end - first.start)) / 2
	if padding < 0 {
		padding = 0
	}

	startOff := first.start - padding
	if startOff < 0 {
		startOff = 0
	}
	endOff := last.end + padding
	if endOff > len(content) {
		endOff = len(content)
	}

	// Snap to the nearest preceding / following word boundary so fragments
	// don't begin or end mid-word. Keeps truncation visually clean.
	startOff = snapLeft(content, startOff)
	endOff = snapRight(content, endOff)

	fragment := buildFragment(content, startOff, endOff, cluster, opts)
	matched := uniqueLowercase(cluster)

	return Highlight{
		Fragment:     fragment,
		MatchedTerms: matched,
		StartOffset:  startOff,
		EndOffset:    endOff,
	}
}

// buildFragment stitches together the prefix (raw content up to the first
// hit), each hit wrapped in open/close tags, interleaved with the raw
// content between consecutive hits, and finally the suffix.
func buildFragment(content string, startOff, endOff int, cluster []termHit, opts HighlightOptions) string {
	var b strings.Builder
	b.Grow((endOff - startOff) + len(cluster)*(len(opts.OpenTag)+len(opts.CloseTag)))
	cursor := startOff
	for _, h := range cluster {
		if h.start < cursor {
			continue // defensive; shouldn't happen with properly sorted input
		}
		if h.start > endOff {
			break
		}
		b.WriteString(content[cursor:h.start])
		b.WriteString(opts.OpenTag)
		b.WriteString(content[h.start:h.end])
		b.WriteString(opts.CloseTag)
		cursor = h.end
	}
	if cursor < endOff {
		b.WriteString(content[cursor:endOff])
	}

	// Add ellipsis markers when the fragment is a slice of a larger doc.
	prefix := ""
	suffix := ""
	if startOff > 0 {
		prefix = "…"
	}
	if endOff < len(content) {
		suffix = "…"
	}
	if prefix == "" && suffix == "" {
		return b.String()
	}
	return prefix + b.String() + suffix
}

// snapLeft advances `i` rightward until it sits at a word boundary,
// so the fragment doesn't begin mid-word. Caps the walk at half the default
// fragment size to stop pathological inputs (one-long-token docs) from
// spinning; it then starts mid-word, but never inside a character.
func snapLeft(content string, i int) int {
	for i < len(content) && !utf8.RuneStart(content[i]) {
		i++
	}
	limit := min(i+defaultHighlightFragmentSize/2, len(content))
	for j := i; j < limit; {
		if !wordCharBefore(content, j) || !wordCharAt(content, j) {
			return j
		}
		_, size := utf8.DecodeRuneInString(content[j:])
		j += size
	}
	return i
}

// snapRight moves `i` leftward to the nearest word boundary so the
// fragment doesn't cut mid-word either, nor inside a character.
func snapRight(content string, i int) int {
	if i >= len(content) {
		return len(content)
	}
	for i > 0 && !utf8.RuneStart(content[i]) {
		i--
	}
	floor := max(i-defaultHighlightFragmentSize/2, 0)
	for j := i; j > floor; {
		if !wordCharBefore(content, j) || !wordCharAt(content, j) {
			return j
		}
		_, size := utf8.DecodeLastRuneInString(content[:j])
		j -= size
	}
	return i
}

// uniqueLowercase collects the distinct matched terms present in a cluster
// so the Highlight.MatchedTerms slice reflects what the fragment actually
// shows, not the whole query term list.
func uniqueLowercase(cluster []termHit) []string {
	seen := make(map[string]struct{}, len(cluster))
	out := make([]string, 0, len(cluster))
	for _, h := range cluster {
		if _, ok := seen[h.term]; ok {
			continue
		}
		seen[h.term] = struct{}{}
		out = append(out, h.term)
	}
	return out
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

// The server's answers to a DICOM import, put together over its requests.
// Answers are read field by field: one that is missing, or of another type,
// is left out of the summary instead of failing an import that succeeded.
// Every string of an answer, and every file name, is printed through printable.

// dicomSeries is one series of the summary.
type dicomSeries struct {
	key    string
	slices float64
	state  string
	reason string // why the server did not store it, or not its pixels
	failed bool
	// noPixels: the server stored the series' metadata only.
	noPixels bool
}

// dicomReport collects the answers. A series that went out in several
// requests is in several answers: the last one counts, but a failure stays.
type dicomReport struct {
	src      *dicomSource
	answers  []json.RawMessage
	studies  []string
	series   []*dicomSeries
	byKey    map[string]*dicomSeries
	seen     map[string]bool // study keys in studies
	problems int
	refused  float64 // files the server counts as failed
}

func newDicomReport(src *dicomSource) *dicomReport {
	return &dicomReport{src: src, byKey: map[string]*dicomSeries{}, seen: map[string]bool{}}
}

// add reads the answer to the request that carried batch.
func (r *dicomReport) add(raw []byte, batch []dicomFile) error {
	var answer map[string]any
	if err := json.Unmarshal(raw, &answer); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	r.answers = append(r.answers, raw)
	r.addSeries(answer["series"])
	for _, item := range asList(answer["studies"]) {
		study := asMap(item)
		r.addStudy(study)
		r.addSeries(study["series"])
	}
	for _, field := range []string{"problems", "errors"} {
		for _, item := range asList(answer[field]) {
			r.addProblem(item, batch)
		}
	}
	r.refused += asFloat(answer["failed"])
	return nil
}

func (r *dicomReport) addStudy(study map[string]any) {
	key := asString(study["key"])
	if key == "" || r.seen[key] {
		return
	}
	r.seen[key] = true
	line := printable(key)
	if subject := asString(study["subjectId"]); subject != "" {
		line += "\tsubject " + printable(subject)
	}
	r.studies = append(r.studies, line)
}

func (r *dicomReport) addSeries(list any) {
	for _, item := range asList(list) {
		m := asMap(item)
		key := asString(m["key"])
		s := r.byKey[key]
		if s == nil {
			s = &dicomSeries{key: key}
			r.series = append(r.series, s)
			if key != "" {
				r.byKey[key] = s
			}
		}
		s.slices = asFloat(firstOf(m, "sliceCount", "slices"))
		s.state = asString(firstOf(m, "state", "importState"))
		if stored, known := m["hasPixels"].(bool); known {
			s.noPixels = !stored
		}
		if reason := asString(firstOf(m, "error", "reason")); reason != "" {
			s.reason = reason
		}
		s.failed = s.failed || s.state == "failed" || asString(m["error"]) != ""
	}
}

// addProblem shows one problem at once, on stderr only: it names a local
// file, which belongs on the user's terminal and not in a saved result.
func (r *dicomReport) addProblem(item any, batch []dicomFile) {
	r.problems++
	text := asString(item)
	if m := asMap(item); m != nil {
		text = asString(firstOf(m, "message", "problem", "reason", "error", "code"))
		if entry, given := m["entry"].(float64); given {
			text = fmt.Sprintf("%s: %s", r.entryName(entry, batch), text)
		}
	}
	fmt.Fprintln(os.Stderr, "!", printable(text))
}

// entryName is the local file behind an entry number. The entries of a ZIP
// are the server's count of its content, so those keep their number, and so
// does whatever is not the number of a file in the batch: the server chose it.
func (r *dicomReport) entryName(entry float64, batch []dicomFile) string {
	if r.src.ext != ".zip" && entry >= 1 && entry <= float64(len(batch)) && entry == math.Trunc(entry) {
		return filepath.FromSlash(batch[int(entry)-1].name)
	}
	return "entry " + strconv.FormatFloat(entry, 'g', -1, 64)
}

// incomplete reports a series whose pixels cannot be read.
func (s *dicomSeries) incomplete() bool { return s.failed || s.state == "partial" }

func (r *dicomReport) print(collection string) {
	if outputJSON {
		printDicomJSON(r.src, r.answers)
		return
	}
	if len(r.answers) == 0 {
		return
	}
	fmt.Printf("%d study(ies), %d series in %s\n", len(r.studies), len(r.series), collection)
	for _, study := range r.studies {
		fmt.Println("study", study)
	}
	for _, s := range r.series {
		mark, state := "✓", s.state
		if s.noPixels {
			mark, state = "!", "stored without pixels"
		}
		if s.incomplete() {
			mark = "✗"
		}
		if s.failed {
			state = "failed"
		}
		if s.reason != "" {
			state += ": " + s.reason
		}
		fmt.Printf("%s series %s\t%.0f slice(s)\t%s\n", mark, printable(s.key), s.slices, printable(state))
	}
	if r.src.notDicom+r.src.notRegular > 0 {
		fmt.Println(r.src.skipped())
	}
}

// failure is the error an import with every request answered ends with.
func (r *dicomReport) failure() error {
	incomplete := 0
	for _, s := range r.series {
		if s.incomplete() {
			incomplete++
		}
	}
	switch {
	case incomplete > 0:
		return fmt.Errorf("%d of %d series not stored completely", incomplete, len(r.series))
	case len(r.series) == 0:
		return errors.New("the server stored no series")
	case r.refused > 0:
		return fmt.Errorf("the server refused %.0f file(s)", r.refused)
	}
	return nil
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// firstOf is the value of the first of names that m has.
func firstOf(m map[string]any, names ...string) any {
	for _, name := range names {
		if v, ok := m[name]; ok {
			return v
		}
	}
	return nil
}

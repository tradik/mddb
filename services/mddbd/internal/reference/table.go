package reference

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

//go:embed entries.json
var shipped []byte

// ErrTable marks a table that cannot be used.
var ErrTable = errors.New("reference: invalid table of reference values")

// file is the form of a table: a study is written once and named by its entries.
type file struct {
	Studies []Study `json:"studies"`
	Entries []row   `json:"entries"`
}

// row is an entry with the id of its study in place of the study.
type row struct {
	Entry

	Study string `json:"study"`
}

// Entries are those that come with the package.
func Entries() []Entry { return must(LoadEntries(bytes.NewReader(shipped))) }

// must panics on an error, which a test of the shipped table rules out.
func must(table []Entry, err error) []Entry {
	if err != nil {
		panic(err)
	}
	return table
}

// LoadEntries reads a table, such as entries.json with rows added or taken out.
// It is refused as a whole when one row cannot be used.
func LoadEntries(r io.Reader) ([]Entry, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	var in file
	if err := decoder.Decode(&in); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTable, err)
	}
	if decoder.More() {
		return nil, fmt.Errorf("%w: there is something after the table", ErrTable)
	}
	studies := map[string]*Study{}
	for i := range in.Studies {
		s := &in.Studies[i]
		if err := s.check(); err != nil {
			return nil, fmt.Errorf("%w: study %d %q: %w", ErrTable, i+1, s.ID, err)
		}
		if studies[s.ID] != nil {
			return nil, fmt.Errorf("%w: two studies have the id %q", ErrTable, s.ID)
		}
		studies[s.ID] = s
	}
	out, seen := make([]Entry, len(in.Entries)), map[string]bool{}
	for i := range in.Entries {
		e, study := &in.Entries[i].Entry, studies[in.Entries[i].Study]
		if study == nil {
			return nil, fmt.Errorf("%w: entry %d %q: the table has no study %q", ErrTable, i+1, e.ID, in.Entries[i].Study)
		}
		if err := e.check(); err != nil {
			return nil, fmt.Errorf("%w: entry %d %q: %w", ErrTable, i+1, e.ID, err)
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("%w: two entries have the id %q", ErrTable, e.ID)
		}
		seen[e.ID] = true
		e.Study = *study
		out[i] = *e
	}
	return out, nil
}

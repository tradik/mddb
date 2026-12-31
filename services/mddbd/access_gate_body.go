package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Which collections a JSON body names, for the access gate.
//
// The gate has to see at least what any handler's decoder sees: a decoder
// takes the first value of a body and stops, matches field names without
// regard to case, and lets a repeated field win over the one before. So the
// body must be a single object, every field that folds to a collection field
// counts, and each of its occurrences is checked.

// errBodyNotObject refuses a body that is not exactly one JSON object.
var errBodyNotObject = errors.New("the request body must be a single JSON object")

// bodyCollections are the collections a body names.
type bodyCollections struct {
	names []string
	// collection reports whether a decoder is sure to find a "collection":
	// the field is there, and no occurrence of it is empty.
	collection bool
	blank      bool // an occurrence of "collection" is empty or no string
}

// readBodyCollections reads the collections raw names in its top level. An
// empty body and null name none.
func readBodyCollections(raw []byte) (bodyCollections, error) {
	var found bodyCollections
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, err := dec.Token()
	switch {
	case errors.Is(err, io.EOF):
		return found, nil
	case err == nil && open == nil:
		return found, endOfBody(dec)
	case open != json.Delim('{'):
		return found, errBodyNotObject
	}
	for dec.More() {
		if found.readField(dec) != nil {
			return bodyCollections{}, errBodyNotObject
		}
	}
	if _, err := dec.Token(); err != nil || endOfBody(dec) != nil { // the closing brace, then nothing
		return bodyCollections{}, errBodyNotObject
	}
	return found, nil
}

// endOfBody refuses anything but whitespace after the body's value.
func endOfBody(dec *json.Decoder) error {
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errBodyNotObject
	}
	return nil
}

// readField reads one field of the body and keeps the collections in it.
func (b *bodyCollections) readField(dec *json.Decoder) error {
	key, err := dec.Token()
	if err != nil {
		return err
	}
	name, _ := key.(string)
	if !isCollectionField(name) {
		return dec.Decode(&skippedValue{})
	}
	var value any
	if err := dec.Decode(&value); err != nil {
		return err
	}
	b.add(name, value)
	return nil
}

// add keeps the names in the value of a collection field.
func (b *bodyCollections) add(field string, value any) {
	if strings.EqualFold(field, "collection") {
		one, _ := value.(string)
		b.blank = b.blank || one == ""
		b.collection = !b.blank
	}
	b.names = append(b.names, namesIn(value)...)
}

// isCollectionField reports whether a decoder may store the field name in a
// collection field: the names alias resolution knows, in any case.
func isCollectionField(name string) bool {
	for _, fields := range [][]string{aliasStringFields, aliasListFields} {
		for _, f := range fields {
			if strings.EqualFold(name, f) {
				return true
			}
		}
	}
	return false
}

// skippedValue is a field's value that is checked for syntax and not kept, so
// the documents of a large batch are not copied.
type skippedValue struct{}

// UnmarshalJSON drops the value.
func (*skippedValue) UnmarshalJSON([]byte) error { return nil }

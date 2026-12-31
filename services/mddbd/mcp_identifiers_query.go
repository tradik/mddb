package main

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
)

// mcpPayloadArgs are the arguments that carry what a call writes. Naming a
// patient there reads nothing.
var mcpPayloadArgs = []string{"meta", "documents"}

// mcpFreeTextArgs are the arguments that hold words to look for or to store,
// never the name of a metadata key.
var mcpFreeTextArgs = []string{"content", "content_md", "contentMd", "query", "q", "text"}

// checkQuery refuses a call that names an identifier outside what it writes: a
// filter, an order, a facet or a schema on one would tell, by what it finds,
// what the answer does not show.
func (g *identifierGuard) checkQuery(args map[string]any) error {
	if g == nil || g.open || !asksByIdentifier(args) || !g.holdsDicom() {
		return nil
	}
	return errMCPIdentifierQuery
}

// asksByIdentifier looks through a call's own arguments.
func asksByIdentifier(args map[string]any) bool {
	for name, value := range args {
		_, isText := value.(string)
		if slices.Contains(mcpPayloadArgs, name) || isText && slices.Contains(mcpFreeTextArgs, name) {
			continue
		}
		if namesIdentifier(name) || valueNamesIdentifier(value) {
			return true
		}
	}
	return false
}

// valueNamesIdentifier looks through a decoded value, keys included.
func valueNamesIdentifier(value any) bool {
	switch v := value.(type) {
	case string:
		return namesIdentifier(v)
	case []string:
		return slices.ContainsFunc(v, namesIdentifier)
	case []any:
		return slices.ContainsFunc(v, valueNamesIdentifier)
	case map[string]any:
		for key, item := range v {
			if namesIdentifier(key) || valueNamesIdentifier(item) {
				return true
			}
		}
	}
	return false
}

// namesIdentifier finds a key as a word of a text, so that "meta.patientId",
// "patientId:desc" and a filter written as JSON name it, and "patientIdentity"
// does not.
func namesIdentifier(text string) bool {
	words := strings.FieldsFunc(text, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return slices.ContainsFunc(words, func(word string) bool {
		return slices.ContainsFunc(dicomIdentifierKeys, func(key string) bool { return strings.EqualFold(word, key) })
	})
}

// resourceArgs are the parameters of a resource URI as a tool's arguments.
func resourceArgs(uri *url.URL) map[string]any {
	args := map[string]any{}
	for name, values := range uri.Query() {
		if !slices.Contains(mcpFreeTextArgs, name) {
			args[name] = values
		}
	}
	return args
}

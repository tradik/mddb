package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Text from a server or a file name on its way to the terminal. An escape
// sequence in it could rewrite what is on the screen, and a line break could
// pass for a line of this program.

// printable replaces every rune that is not printable with U+FFFD: control
// characters, line breaks, tabs, and the marks that reverse text direction.
// Letters of every script stay.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, s)
}

// printableJSON writes the same runes of a compact JSON text as \u escapes,
// so the text prints safely and decodes to the same value.
func printableJSON(raw []byte) string {
	var out strings.Builder
	for _, r := range string(raw) {
		if unicode.IsPrint(r) {
			out.WriteRune(r)
			continue
		}
		for _, unit := range utf16.AppendRune(nil, r) {
			fmt.Fprintf(&out, `\u%04x`, unit)
		}
	}
	return out.String()
}

// printableError shows err through printable and leaves it reachable for
// errors.As.
type printableError struct{ error }

func (e printableError) Error() string { return printable(e.error.Error()) }
func (e printableError) Unwrap() error { return e.error }

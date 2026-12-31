package main

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The names of a mask: its label, the caller's text, and the last part of its
// key, which is made from it.

// dicomMaxLabel bounds a label and a mask name, in bytes.
const dicomMaxLabel = 64

// dicomMaskLabel is a label on one line, printable and of bounded length.
func dicomMaskLabel(text string) string {
	return clipDicomText(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) || unicode.IsSpace(r) {
			return r
		}
		return -1
	}, text), dicomMaxLabel)
}

// dicomLetters are Latin letters that do not decompose into a plain letter and
// an accent.
var dicomLetters = strings.NewReplacer("ł", "l", "ø", "o", "đ", "d", "ß", "ss", "æ", "ae", "œ", "oe")

// dicomMaskSlug makes the last part of a mask's key from a name: lowercase
// letters and digits, with a hyphen for whatever is between them. It is empty
// for a name without a Latin letter or a digit.
func dicomMaskSlug(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range norm.NFKD.String(dicomLetters.Replace(strings.ToLower(name))) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			gap = false
			b.WriteRune(r)
		case !unicode.Is(unicode.Mn, r):
			gap = true
		}
	}
	slug := b.String()
	return strings.TrimRight(slug[:min(len(slug), dicomMaxLabel)], "-")
}

// dicomMaskNames returns the label and the slug of a mask, the slug from name
// if there is one.
func dicomMaskNames(label, name string) (cleanLabel, slug string, err error) {
	if cleanLabel = dicomMaskLabel(label); cleanLabel == "" {
		return "", "", dicomInvalid("a mask needs a label")
	}
	source := name
	if source == "" {
		source = cleanLabel
	}
	if slug = dicomMaskSlug(source); slug == "" {
		return "", "", dicomInvalid("no key can be made from this label: give a name with letters a to z or digits")
	}
	return cleanLabel, slug, nil
}

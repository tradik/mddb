package dicom

import "strings"

// latin2 holds the characters 0xA0 to 0xFF of ISO/IEC 8859-2.
var latin2 = []rune("\u00a0Ą˘Ł¤ĽŚ§¨ŠŞŤŹ\u00adŽŻ°ą˛ł´ľśˇ¸šşťź˝žż" +
	"ŔÁÂĂÄĹĆÇČÉĘËĚÍÎĎĐŃŇÓÔŐÖ×ŘŮÚŰÜÝŢßŕáâăäĺćçčéęëěíîďđńňóôőö÷řůúűüýţ˙")

type textDecoder func([]byte) string

func decodeLatin1(b []byte) string {
	runes := make([]rune, len(b))
	for i, c := range b {
		runes[i] = rune(c)
	}
	return string(runes)
}

func decodeLatin2(b []byte) string {
	runes := make([]rune, len(b))
	for i, c := range b {
		runes[i] = rune(c)
		if c >= 0xA0 {
			runes[i] = latin2[c-0xA0]
		}
	}
	return string(runes)
}

func decodeUTF8(b []byte) string { return strings.ToValidUTF8(string(b), "\uFFFD") }

// textDecoderFor maps Specific Character Set (PS3.3 section C.12.1.1.2) to a
// decoder. The "ISO 2022" names denote the same sets with code extensions; those
// switch sets inside a value, which is not implemented.
func textDecoderFor(characterSet string) (decode textDecoder, warning string) {
	first, _, extended := strings.Cut(characterSet, `\`)
	if extended {
		warning = "character set code extensions are not supported; some text may be wrong"
	}
	switch strings.Replace(strings.TrimSpace(first), "ISO 2022 IR ", "ISO_IR ", 1) {
	case "", "ISO_IR 6", "ISO_IR 100":
		return decodeLatin1, warning
	case "ISO_IR 101":
		return decodeLatin2, warning
	case "ISO_IR 192":
		return decodeUTF8, warning
	default:
		return decodeLatin1, "the character set is not supported; text was read as Latin-1"
	}
}

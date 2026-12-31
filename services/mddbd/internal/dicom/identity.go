package dicom

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Identity holds the attributes that identify a person or a visit. Treat it as
// personal health data.
type Identity struct {
	PatientName PersonName
	PatientID   string
	// IssuerOfPatientID names who assigned PatientID; numbers of different
	// issuers may coincide.
	IssuerOfPatientID string
	PatientBirthDate  string
	PatientSex        string
	PatientAge        string
	// PatientWeight is in kg, PatientSize in m; nil when not stated.
	PatientWeight, PatientSize *float64
	AccessionNumber            string
	InstitutionName            string
	ReferringPhysicianName     PersonName
}

// String keeps the values out of anything that formats an Instance with %v.
func (Identity) String() string { return "[identity withheld]" }

// PersonName is a PN value split into its components (PS3.5 section 6.2.1). The
// ideographic and phonetic forms are kept whole.
type PersonName struct {
	Family, Given, Middle, Prefix, Suffix string
	Ideographic, Phonetic                 string
}

func parsePersonName(s string) PersonName {
	var groups [3]string
	copy(groups[:], strings.SplitN(s, "=", len(groups)))
	var parts [5]string
	copy(parts[:], strings.SplitN(groups[0], "^", len(parts)))
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return PersonName{
		Family: parts[0], Given: parts[1], Middle: parts[2], Prefix: parts[3], Suffix: parts[4],
		Ideographic: groups[1], Phonetic: groups[2],
	}
}

// pseudonymBytes is how much of the HMAC is kept: 128 bits, so that two values
// do not collide by chance.
const pseudonymBytes = 16

// Pseudonym maps value to 32 hexadecimal digits that are always the same for the
// same key. The key must be random and secret: patient numbers are guessable, so
// whoever has the key can recompute the pseudonyms. An empty value gives "",
// since files without a patient number do not belong to one patient.
func Pseudonym(key []byte, value string) string {
	if value == "" {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil)[:pseudonymBytes])
}

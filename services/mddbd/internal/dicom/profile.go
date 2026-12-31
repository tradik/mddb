package dicom

import (
	"slices"
	"strconv"
	"strings"
)

// ProfileAttribute is an attribute that the Basic Application Level
// Confidentiality Profile (PS3.15 Annex E) removes or replaces.
type ProfileAttribute struct {
	// Name is the keyword of the attribute in the data dictionary.
	Name string
	// Technical says the value is returned in Instance.Tech. All others are
	// either in Instance.Identity or were not read at all.
	Technical bool
}

// ProfileAttributes lists, by name, the profile attributes that have a value
// anywhere in the file before its pixel data. It never returns the values.
//
// Nested attributes are found where the encoding shows the nesting. Implicit VR
// files do not mark a sequence of defined length, so those are not looked into.
func (in *Instance) ProfileAttributes() []ProfileAttribute {
	list := make([]ProfileAttribute, len(in.present))
	for i, name := range in.present {
		list[i] = ProfileAttribute{Name: name, Technical: technicalNames[name]}
	}
	return list
}

var profileIndex = func() map[tag]string {
	fields := strings.Fields(profileTable)
	m := make(map[tag]string, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		m[parseTag(fields[i])] = fields[i+1]
	}
	return m
}()

// parseTag reads the eight digits of a tag. The input is the table above, so a
// typo in it shows up as a missing tag in the tests, not as an error here.
func parseTag(s string) tag {
	n, _ := strconv.ParseUint(s, 16, 32)
	return tag(n)
}

// technicalNames are the keywords of the attributes that end up in Technical.
var technicalNames = func() map[string]bool {
	m := make(map[string]bool, len(attributes))
	for _, a := range attributes {
		m[a.keyword] = !withheldNames[a.keyword]
	}
	return m
}()

// withheldNames are the attributes that are read but returned in Identity, or
// only as a yes or no.
var withheldNames = map[string]bool{
	"PatientName": true, "PatientID": true, "IssuerOfPatientID": true, "ContrastBolusAgent": true, "PatientBirthDate": true, "PatientSex": true,
	"PatientAge": true, "PatientSize": true, "PatientWeight": true, "AccessionNumber": true, "InstitutionName": true, "ReferringPhysicianName": true,
}

// profileName returns the keyword of a profile attribute, "" for others.
func profileName(t tag) string {
	if t.group()%2 != 0 {
		return "PrivateAttributes"
	}
	// Curves and overlays repeat over the even groups 50xx and 60xx.
	switch {
	case t&0xFF000000 == 0x50000000:
		return "CurveData"
	case t&0xFF00FFFF == 0x60003000:
		return "OverlayData"
	case t&0xFF00FFFF == 0x60004000:
		return "OverlayComments"
	}
	return profileIndex[t]
}

func sortedNames(set map[string]struct{}) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

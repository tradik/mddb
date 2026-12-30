package dicom

import (
	"reflect"
	"slices"
	"testing"
)

func TestPersonNameGroups(t *testing.T) {
	name := parsePersonName("A^B=C^D=E^F")
	check(t, "name", name, PersonName{Family: "A", Given: "B", Ideographic: "C^D", Phonetic: "E^F"})
}

func TestCharacterSets(t *testing.T) {
	cases := []struct {
		name, set, raw, want string
		warned               bool
	}{
		{"default", "", "Kowalski^Jan", "Kowalski", false},
		{"latin 1", "ISO_IR 100", "M\xfcller^A", "Müller", false},
		{"latin 2", "ISO_IR 101", "\xa3\xb1cki^\xaeaneta", "Łącki", false},
		{"latin 2 extended name", "ISO 2022 IR 101", "\xa3\xb1cki^A", "Łącki", false},
		{"utf-8", "ISO_IR 192", "Łącki^Żaneta", "Łącki", false},
		{"broken utf-8", "ISO_IR 192", "A\xff^B", "A\uFFFD", false},
		{"code extensions", `\ISO 2022 IR 87`, "Smith^A", "Smith", true},
		{"unknown", "GB18030", "Smith^\xe9", "Smith", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := dataset{}.with(0x00100010, "PN", c.raw)
			if c.set != "" {
				d = d.with(tagCharacterSet, "CS", c.set)
			}
			in := mustParse(t, d.file(uidExplicit), Options{})
			check(t, "family name", in.Identity.PatientName.Family, c.want)
			check(t, "warned", len(in.Warnings) > 0, c.warned)
		})
	}
	check(t, "latin 2 table", len(latin2), 96)
}

func TestXRayAttributes(t *testing.T) {
	d := identified("DX").
		with(0x00080008, "CS", `ORIGINAL\PRIMARY\`).
		with(0x00080032, "TM", "10").
		with(0x00080033, "TM", "10:15").
		with(0x00080068, "CS", "FOR PRESENTATION").
		with(0x00181114, "DS", "1.1").
		with(0x00181150, "IS", "12").
		with(0x00181151, "IS", "+200").
		with(0x00181152, "IS", "3").
		with(0x00181164, "DS", `0.14\0.15`).
		with(0x00185101, "CS", "PA").
		with(0x00187004, "CS", "SCINTILLATOR").
		with(0x00200020, "CS", `L\F`).
		with(0x00200062, "CS", "U").
		with(0x00281040, "CS", "LIN").
		with(0x00281041, "SS", u16(0xFFFF)).
		with(0x20500020, "CS", "INVERSE").
		with(0x00280301, "CS", "YES").
		with(0x00280302, "CS", "NO")
	tech := mustParse(t, d.file(uidBig), Options{}).Tech
	checkSlice(t, "image type", tech.ImageType, "ORIGINAL", "PRIMARY", "")
	check(t, "acquisition time", tech.AcquisitionTime, "10")
	check(t, "content time", tech.ContentTime, "10:15")
	check(t, "intent", tech.PresentationIntentType, "FOR PRESENTATION")
	check(t, "magnification", *tech.EstimatedRadiographicMagnificationFactor, 1.1)
	check(t, "exposure time", *tech.ExposureTime, 12)
	check(t, "tube current", *tech.XRayTubeCurrent, 200)
	check(t, "exposure", *tech.Exposure, 3)
	check(t, "view", tech.ViewPosition, "PA")
	check(t, "detector", tech.DetectorType, "SCINTILLATOR")
	checkSlice(t, "patient orientation", tech.PatientOrientation, "L", "F")
	check(t, "laterality", tech.ImageLaterality, "U")
	check(t, "intensity", tech.PixelIntensityRelationship, "LIN")
	check(t, "intensity sign", *tech.PixelIntensityRelationshipSign, -1)
	check(t, "shape", tech.PresentationLUTShape, "INVERSE")
	check(t, "burned in", tech.BurnedInAnnotation.String(), "yes")
	check(t, "recognizable", tech.RecognizableVisualFeatures.String(), "no")
	check(t, "contrast", tech.ContrastUsed.String(), "unknown")
}

func TestContrast(t *testing.T) {
	base := identified("CT")
	for name, c := range map[string]struct {
		d    dataset
		want Flag
	}{
		"agent":    {base.with(0x00180010, "LO", "ANY AGENT"), FlagYes},
		"none":     {base.with(0x00180010, "LO", "None"), FlagNo},
		"empty":    {base.with(0x00180010, "LO", ""), FlagUnknown},
		"sequence": {base.with(tagContrastSequence, "SQ", items{list: [][]field{{}}}), FlagYes},
	} {
		check(t, name, mustParse(t, c.d.file(uidExplicit), Options{}).Tech.ContrastUsed, c.want)
	}
}

func TestInvalidValuesAreLeftOut(t *testing.T) {
	d := identified("CT").
		with(0x00080018, "UI", "PHANTOM").
		with(0x00080020, "DA", "PHANTOM").
		with(0x00080022, "DA", "2026.02.03").
		with(0x00080030, "TM", "PHANTOM").
		with(0x00080032, "TM", "996199").
		with(0x00180050, "DS", "PHANTOM").
		with(0x00180060, "DS", "1e").
		with(0x00180088, "DS", "1e40").
		with(0x00200011, "IS", "PHANTOM").
		with(0x00280010, "US", []byte{1, 0, 2, 0}).
		with(0x00280030, "DS", `1\2\3`).
		with(0x00280301, "CS", "PHANTOM").
		with(0x00281050, "DS", `4711\x`).
		with(0x00281053, "DS", " ").
		with(tagFunctionalGroups, "SQ", items{list: [][]field{{}, {}}})
	in := mustParse(t, d.file(uidExplicit), Options{})
	check(t, "warnings", len(in.Warnings), 13)
	checkNoIdentity(t, in.Warnings...)
	tech := in.Tech
	check(t, "old date form", tech.AcquisitionDate, "2026-02-03")
	check(t, "dates", tech.SOPInstanceUID+tech.StudyDate+tech.StudyTime+tech.AcquisitionTime, "")
	check(t, "numbers", tech.SliceThickness == nil && tech.KVP == nil && tech.SpacingBetweenSlices == nil &&
		tech.SeriesNumber == nil && tech.Rows == nil && tech.PixelSpacing == nil && tech.WindowCenter == nil &&
		tech.RescaleSlope == nil, true)
}

func TestAttributesTable(t *testing.T) {
	check(t, "in tag order", slices.IsSortedFunc(attributes, func(a, b attribute) int { return int(a.tag) - int(b.tag) }), true)
	for _, a := range attributes {
		if name := profileIndex[a.tag]; name != "" && name != a.keyword {
			t.Errorf("%s is called %s in the profile", a.keyword, name)
		}
	}
}

// Every attribute must land in the field that carries its name.
func TestAttributesFillTheirField(t *testing.T) {
	candidates := []string{"YES", "20260131", "12", "1.5", `1\2`, `1\2\3`, `1\2\3\4\5\6`, "\x01\x00"}
	for _, a := range attributes {
		if a.keyword == "ContrastBolusAgent" {
			continue
		}
		in := &Instance{}
		fill := &filler{inst: in, order: explicitLE.order, decode: decodeLatin1}
		if !slices.ContainsFunc(candidates, func(c string) bool { return a.set(fill, []byte(c)) }) {
			t.Errorf("%s: no candidate value fits", a.keyword)
			continue
		}
		field := reflect.ValueOf(in.Tech).FieldByName(a.keyword)
		if !field.IsValid() {
			field = reflect.ValueOf(in.Identity).FieldByName(a.keyword)
		}
		if !field.IsValid() || field.IsZero() {
			t.Errorf("%s did not fill the field of that name", a.keyword)
		}
	}
}

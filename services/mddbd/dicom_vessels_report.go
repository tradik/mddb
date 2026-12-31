package main

import (
	"fmt"
	"strings"

	"mddb/internal/vessels"
)

// The section vessels of a report: the study itself and the dates before it.
// dicom_vessels_report_change.go has what changed between them.

var (
	vesselSystemLabels = map[string]string{vessels.Arterial: "arteries", vessels.Venous: "veins", vessels.Portal: "portal veins"}
	vesselKindLabels   = map[string]string{
		vessels.KindNarrowing: "narrower part", vessels.KindWidening: "wider part", vessels.KindContrastStop: "end of the contrast agent",
		vessels.KindDefect: "part without contrast agent inside a vessel", vessels.KindCalcium: "calcium around much of the wall",
	}
	// vesselMarkLabels say what a place was marked by.
	vesselMarkLabels = map[string]string{
		"diameterPercent": "diameter below that of the vessel before and behind", "wideningRatio": "diameter over that of the vessel before and behind",
		"calibreMm": "diameter at the end", "calciumShare": "part of the circumference with calcium", "volumeMm3": "volume of the part",
	}
	// vesselLabels are the names without a side.
	vesselLabels = map[string]string{
		vessels.NameUnnamed: "vessel without a name", vessels.NameAorta: "aorta", vessels.NameCoeliac: "coeliac trunk", vessels.NameHepaticArtery: "hepatic artery",
		vessels.NameSplenicArtery: "splenic artery", vessels.NameSuperiorArtery: "superior mesenteric artery", vessels.NameInferiorArtery: "inferior mesenteric artery",
		vessels.NameRenalArtery: "renal artery", vessels.NameAccessoryRenal: "accessory renal artery", vessels.NameCommonIliac: "common iliac artery",
		vessels.NameIliac: "iliac artery", vessels.NameExternalIliac: "external iliac artery", vessels.NameInternalIliac: "internal iliac artery",
		vessels.NameCommonFemoral: "common femoral artery", vessels.NameVenaCava: "inferior vena cava", vessels.NameRenalVein: "renal vein",
		vessels.NameAccessoryVein: "accessory renal vein", vessels.NameHepaticVein: "hepatic vein", vessels.NameCommonIliacVein: "common iliac vein",
		vessels.NameIliacVein: "iliac vein", vessels.NameExternalVein: "external iliac vein", vessels.NameInternalVein: "internal iliac vein",
		vessels.NamePortalVein: "portal vein", vessels.NameSplenicVein: "splenic vein", vessels.NameSuperiorVein: "superior mesenteric vein",
	}
)

// vesselWords is the name of a vessel in words. One with a side ends in Left or
// Right.
func vesselWords(name string) string {
	for _, side := range []string{"Left", "Right"} {
		if base, ok := strings.CutSuffix(name, side); ok {
			return strings.ToLower(side) + " " + labelled(vesselLabels, base)
		}
	}
	return labelled(vesselLabels, name)
}

func vesselMarks(v *vessels.Vessels) []string {
	var out []string
	for i := range v.PlacesToReview {
		p := &v.PlacesToReview[i]
		at := fmt.Sprintf("%s mm from its beginning", dicomNumber(p.DistanceMm))
		text := fmt.Sprintf("%s: %s %s: %s, limit %s", joinWords(vesselWords(p.Name), at, labelled(vesselKindLabels, p.Kind)), strings.Join(p.Reasons, " "),
			sentenceStart(labelled(vesselMarkLabels, p.Measurement)), plainAmount(p.Value.Value, p.Unit, intervalError(p.Value.Value, &p.Value.Uncertainty)), dicomNumber(p.Threshold))
		out = append(out, text+". "+clarityWords(p.Confidence))
	}
	return out
}

func (l *dicomMeasures) addVessels(v *vessels.Vessels) {
	l.add("vesselPlacesToReview", new(float64(len(v.PlacesToReview))), nil)
	l.add("vesselSmallestMm", &v.SmallestCalibreMm, nil)
	l.addMeasured("vesselDensityHu", "aorta", &v.Contrast.AortaHu)
	l.addMeasured("vesselDensityHu", "vena cava", v.Contrast.VenaCavaHu)
	l.addMeasured("vesselDensityHu", "portal veins", v.Contrast.PortalHu)
	l.addMeasured("vesselCalciumMm3", "", &v.Calcium.VolumeMm3)
	for i := range v.Systems {
		s := &v.Systems[i]
		if s.Available {
			l.add("vesselFollowedMm", &s.Coverage.LengthMm, nil)
			(*l)[len(*l)-1].At = labelled(vesselSystemLabels, s.System)
		}
	}
	for _, x := range namedVessels(v) {
		at := vesselWords(x.Name)
		l.addMeasured("vesselOriginMm", at, x.OriginMm)
		l.addMeasured("vesselTypicalMm", at, x.TypicalMm)
		if x.Narrowest != nil {
			l.addMeasured("vesselNarrowestPercent", at, &x.Narrowest.DiameterPercent)
		}
		if x.CalciumMm3.Value > 0 {
			l.addMeasured("vesselCalciumMm3", at, &x.CalciumMm3)
		}
	}
}

// namedVessels are those with a name, the first of each like in a comparison. The
// trunk of the arteries is the aorta, which has a section of its own.
func namedVessels(v *vessels.Vessels) []*vessels.Vessel {
	var out []*vessels.Vessel
	seen := map[string]bool{vessels.NameUnnamed: true, vessels.NameAorta: true}
	for i := range v.Systems {
		for j := range v.Systems[i].Vessels {
			if x := &v.Systems[i].Vessels[j]; !seen[x.Name] {
				seen[x.Name] = true
				out = append(out, x)
			}
		}
	}
	return out
}

// vesselsNotAssessed begins with the contrast agent, on which everything depends.
func vesselsNotAssessed(v *vessels.Vessels) []string {
	out := []string{v.Contrast.Statement}
	if !v.TreeAvailable {
		out = append(out, "No branches were followed. "+v.TreeStatement)
	}
	for i := range v.Systems {
		s := &v.Systems[i]
		name := sentenceStart(labelled(vesselSystemLabels, s.System))
		if v.TreeAvailable {
			out = append(out, name+": "+s.Coverage.Statement)
		}
		for j := range s.Coverage.Unresolved {
			u := &s.Coverage.Unresolved[j]
			out = append(out, fmt.Sprintf("Not measured, %s: %s", vesselWords(u.Name), u.Statement))
		}
	}
	switch c := v.VenaCava; {
	case c == nil:
		out = append(out, "The vena cava does not show.")
	case c.Approximate:
		out = append(out, "The outline of the vena cava is an approximation.")
	}
	return out
}

func reportVessels(v *vessels.Vessels) *dicomReportSection {
	s, l := &dicomReportSection{}, dicomMeasures{}
	l.addVessels(v)
	s.Measures = l
	s.Notes = append(vesselsNotAssessed(v), v.Variants...)
	s.close(vesselMarks(v), v.Warnings)
	s.limits(v.Limits)
	return s
}

func vesselsAtDate(result any, d *dicomReportDate) {
	v, l := result.(*vessels.Vessels), dicomMeasures{}
	l.addVessels(v)
	d.Measures, d.ToReview, d.Limits = l, vesselMarks(v), append(vesselsNotAssessed(v), v.Warnings...)
}

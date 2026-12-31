package main

import (
	"mddb/internal/bodycomp/measured"
	"mddb/internal/vessels"
)

// plainVessels is the maxSliceMm for which fullResults has a scan without contrast
// agent.
const plainVessels = 4

// vesselsWithout is the result of a scan without contrast agent.
func vesselsWithout(calcium float64) *vessels.Vessels {
	system := func(name string) vessels.System {
		return vessels.System{System: name, Reason: vessels.ReasonNoContrast, Statement: "The blood holds no contrast agent.", Coverage: vessels.Coverage{Statement: "No branch was followed.", Unresolved: []vessels.Unresolved{}}}
	}
	return &vessels.Vessels{
		Contrast:   vessels.Contrast{State: vessels.StateNone, Statement: "The scan holds no contrast agent.", AortaHu: bowelValue(45, 4)},
		TreeReason: vessels.ReasonNoContrast, TreeStatement: "The blood holds no contrast agent.", SmallestCalibreMm: 3,
		Systems: []vessels.System{system(vessels.Arterial), system(vessels.Venous), system(vessels.Portal)}, VenaCava: &vessels.VenaCava{Approximate: true, Stations: []vessels.CavaStation{{}}},
		Calcium:  vessels.Calcium{VolumeMm3: bowelValue(calcium, 10), Spots: []vessels.Spot{{Region: vessels.RegionLeftIliac, ExpectedCourse: true, VolumeMm3: calcium}, {Region: vessels.RegionElsewhere, VolumeMm3: 7}}, Omitted: 2},
		Variants: []string{}, PlacesToReview: []vessels.Review{}, Warnings: []string{"a warning"}, Limits: []string{"An empty list of places does not mean that the vessels are healthy."},
	}
}

// fullVessels has a narrower left renal artery at the later date.
func fullVessels(later bool) *vessels.Vessels {
	narrower := 0.0
	if later {
		narrower = 2.5
	}
	stations := func(calibre float64) []vessels.Station {
		out := make([]vessels.Station, 9)
		for i := range out {
			out[i] = vessels.Station{DistanceMm: 2.5 * float64(i), Centre: placeAt(90), RadiusMm: calibre / 2, EquivalentMm: bowelValue(calibre, 0.4)}
		}
		return out
	}
	v := vesselsWithout(100 + 60*narrower)
	v.Contrast = vessels.Contrast{State: vessels.StateArterial, Statement: "The scan is in the arterial phase.", AortaHu: bowelValue(320, 8), VenaCavaHu: new(bowelValue(80, 8)), PortalHu: new(bowelValue(90, 9))}
	v.TreeAvailable, v.TreeReason, v.TreeStatement = true, "", "The branches listed under systems were followed."
	const renal, second = vessels.NameRenalArtery + "Left", vessels.NameRenalArtery + "Right"
	vessel := func(name string, segment int, calibre float64) vessels.Vessel {
		return vessels.Vessel{Name: name, Basis: "It leads to the kidney.", Segments: []int{segment}, LengthMm: bowelValue(20, 1), OriginMm: new(bowelValue(calibre, 0.4)), TypicalMm: new(bowelValue(calibre, 0.4)), CalciumMm3: bowelValue(20*narrower, 4),
			Narrowest: &vessels.Narrowing{Segment: segment, DistanceMm: 10, DiameterPercent: bowelValue(10+20*narrower, 6)}}
	}
	arteries := &v.Systems[0]
	arteries.Available, arteries.Reason, arteries.Statement = true, "", "The branches were followed as far as coverage says."
	arteries.Segments = []vessels.Segment{{ID: 0, Name: vessels.NameAorta, Stations: stations(20)}, {ID: 1, Name: renal, Stations: stations(6 - narrower)}, {ID: 2, Name: second, Stations: stations(6)}, {ID: 3, Name: vessels.NameUnnamed, Stations: stations(4)}}
	arteries.Vessels = []vessels.Vessel{{Name: vessels.NameAorta, Segments: []int{0}, CalciumMm3: bowelValue(0, 0)}, vessel(renal, 1, 6-narrower), {Name: vessels.NameUnnamed, Segments: []int{3}}}
	arteries.Coverage = vessels.Coverage{Statement: "3 segments were followed.", LengthMm: 60, Unresolved: []vessels.Unresolved{{Segment: 3, Name: vessels.NameUnnamed, Centre: placeAt(50), Statement: "The lumen becomes thinner than the scan resolves."}}}
	if !later {
		arteries.Vessels = append(arteries.Vessels, vessel(second, 2, 6))
		return v
	}
	arteries.Vessels = append(arteries.Vessels, vessel(vessels.NameCoeliac, 2, 6))
	v.Variants = []string{"Number of arteries found between the trunk and the left kidney: 1."}
	v.PlacesToReview = []vessels.Review{{
		Kind: vessels.KindNarrowing, System: vessels.Arterial, Segment: 1, Name: renal, DistanceMm: 10, Measurement: "diameterPercent", Value: bowelValue(60, 6), Unit: "%",
		Comparison: new(bowelValue(6, 0.4)), Threshold: 50, BeyondMeasurementError: true, Reasons: []string{"The diameter is less there."}, Centre: placeAt(90), Confidence: 0.8,
	}, {Kind: vessels.KindCalcium, System: vessels.Arterial, Name: vessels.NameUnnamed, Measurement: "calciumShare", Value: measured.Value{Value: 0.6}, Threshold: 0.5, Reasons: []string{"Calcium covers it."}}}
	return v
}

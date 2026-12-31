package main

import "mddb/internal/entheses"

// The short forms of the attachment sites for a language model.

type dicomEnthesesBrief struct {
	// Status, Statement and Reasons come first: they say what was looked at.
	Status         string            `json:"status"`
	Statement      string            `json:"statement"`
	Reasons        []entheses.Reason `json:"reasons"`
	PlacesToReview []dicomSiteMark   `json:"placesToReview"`
	// OtherFoci counts the foci that may be a vessel or a vein stone, by kind.
	OtherFoci map[string]int `json:"otherFoci"`
	// SitesNotAssessed are the sites nothing can be said about.
	SitesNotAssessed []dicomSiteBrief    `json:"sitesNotAssessed"`
	SitesAssessed    int                 `json:"sitesAssessed"`
	Iliopsoas        dicomIliopsoasBrief `json:"iliopsoas"`
	ThresholdHu      float64             `json:"thresholdHu"`
	NotAssessed      []string            `json:"notAssessed"`
	Warnings         []string            `json:"warnings"`
	Limits           []string            `json:"limits"`
}

// dicomSiteMark is a place to review at an attachment site.
type dicomSiteMark struct {
	Site string `json:"site"`
	Side string `json:"side"`
	dicomTissueMark
}

type dicomSiteBrief struct {
	Name   string `json:"name"`
	Side   string `json:"side"`
	Reason string `json:"reason"`
}

type dicomIliopsoasBrief struct {
	Level string `json:"level"`
	// Measures has rightAreaCm2, leftAreaCm2, rightMeanHu, leftMeanHu,
	// areaDifferenceCm2 and densityDifferenceHu, each only when it was measured.
	Measures map[string]dicomInterval `json:"measures"`
	// DifferenceBeyondError says for each difference whether it is larger than its
	// error.
	DifferenceBeyondError map[string]bool `json:"differenceBeyondMeasurementError"`
	// Reasons say why a side was not measured.
	Reasons map[string]string `json:"reasons"`
}

func newIliopsoasBrief(m *entheses.Iliopsoas) dicomIliopsoasBrief {
	out := dicomIliopsoasBrief{m.Level, map[string]dicomInterval{}, map[string]bool{}, map[string]string{}}
	for side, muscle := range map[string]*entheses.Muscle{entheses.SideRight: &m.Right, entheses.SideLeft: &m.Left} {
		if muscle.AreaCm2 != nil {
			out.Measures[side+"AreaCm2"] = bowelSpan(muscle.AreaCm2)
		}
		if muscle.MeanHu != nil {
			out.Measures[side+"MeanHu"] = bowelSpan(muscle.MeanHu)
		}
		if muscle.Reason != "" {
			out.Reasons[side] = muscle.Reason
		}
	}
	for name, d := range map[string]*entheses.Difference{"areaDifferenceCm2": m.AreaDifference, "densityDifferenceHu": m.DensityDifference} {
		if d != nil {
			out.Measures[name], out.DifferenceBeyondError[name] = bowelSpan(&d.Value), d.BeyondMeasurementError
		}
	}
	return out
}

func newDicomEnthesesBrief(e *entheses.Entheses) dicomEnthesesBrief {
	out := dicomEnthesesBrief{
		Status: e.Status, Statement: e.Statement, Reasons: e.Reasons, PlacesToReview: make([]dicomSiteMark, len(e.PlacesToReview)), OtherFoci: map[string]int{},
		SitesNotAssessed: []dicomSiteBrief{}, Iliopsoas: newIliopsoasBrief(&e.Iliopsoas), ThresholdHu: e.ThresholdHu,
		NotAssessed: e.NotAssessed, Warnings: e.Warnings, Limits: e.Limits,
	}
	for i := range e.PlacesToReview {
		p := &e.PlacesToReview[i]
		out.PlacesToReview[i] = dicomSiteMark{p.Site, p.Side, dicomTissueMark{p.Kind, dicomNearestVoxel(p.Centre.Voxel), spansOf(p.Measurements), p.Reasons, p.Confidence}}
	}
	for i := range e.Foci {
		if kind := e.Foci[i].Kind; kind == entheses.KindVascular || kind == entheses.KindPhlebolith {
			out.OtherFoci[kind]++
		}
	}
	for i := range e.Sites {
		if s := &e.Sites[i]; s.Assessed {
			out.SitesAssessed++
		} else {
			out.SitesNotAssessed = append(out.SitesNotAssessed, dicomSiteBrief{s.Name, s.Side, s.Reason})
		}
	}
	return out
}

type dicomEnthesesChanges struct {
	Foci []dicomFocusChanges `json:"foci"`
	// Iliopsoas are the changes of the muscles.
	Iliopsoas []dicomJudgedChange `json:"iliopsoas"`
	Warnings  []string            `json:"warnings"`
	Limits    []string            `json:"limits"`
}

type dicomFocusChanges struct {
	Status string `json:"status"`
	Site   string `json:"site"`
	Side   string `json:"side"`
	// Changes are empty for a focus of one date.
	Changes []dicomJudgedChange `json:"changes"`
}

func briefEnthesesChanges(c *entheses.Comparison) dicomEnthesesChanges {
	out := dicomEnthesesChanges{Foci: make([]dicomFocusChanges, len(c.Foci)), Iliopsoas: judgedChanges(iliopsoasChanges(c)), Warnings: c.Warnings, Limits: c.Limits}
	for i := range c.Foci {
		f := &c.Foci[i]
		out.Foci[i] = dicomFocusChanges{f.Status, f.Site, f.Side, judgedChanges(focusChanges(f, ""))}
	}
	return out
}

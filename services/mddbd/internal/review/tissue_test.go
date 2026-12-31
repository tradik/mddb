package review

import (
	"context"
	"errors"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/stats"
)

func liverOf(hu float64, shapes ...drawn) *phantom.Body {
	b := phantom.Plain()
	b.Density[phantom.Liver] = hu
	return draw(b, shapes...)
}

// Vessels and foci do not change the density of the tissue.
func TestTissueLeavesVesselsAndFociOut(t *testing.T) {
	vessel := drawn{phantom.Ellipsoid{Centre: [3]float64{-60, -55, 20}, Radius: [3]float64{60, 7, 7}}, 160}
	s := structure(t, Other, liverOf(50, vessel, drawn{ball(-90, -50, 30, 14), 5}, drawn{ball(-40, -50, 40, 5), 900}), phantom.Liver, -300, 1500)
	tissue, parts, err := s.Tissue(t.Context())
	if err != nil || !near(tissue.MeanHU, 50, 1.5) || !near(tissue.MedianHU, 50, 1.5) || len(parts) != 4 || tissue.VolumeMl < 500 {
		t.Fatalf("%+v %+v %v", tissue, parts, err)
	}
	if tissue.Error == nil || !near(tissue.MeanHU, 50, tissue.Error.PlusMinus+0.5) || tissue.Error.PlusMinus > 2 {
		t.Errorf("%v ± %+v", tissue.MeanHU, tissue.Error)
	}
	if near(s.Density.Mean, 50, 1.5) {
		t.Errorf("the plain mean is %v: the phantom proves nothing", s.Density.Mean)
	}
	rules := LiverRules{40, 10, 10}
	if low := rules.Judge(tissue, parts, &Tissue{MeanHU: 55}); len(low) != 0 {
		t.Errorf("%+v", low)
	}
	low := rules.Judge(Tissue{MeanHU: 30}, parts, &Tissue{MeanHU: 48})
	if len(low) == 1 && low[0].Beyond != nil {
		t.Error("errors that are not known are beyond nothing")
	}
	one := func(hu float64) Tissue {
		return Tissue{MeanHU: hu, Error: stats.Combine(1, stats.Term{Source: stats.SourceNoise, PlusMinus: 2})}
	}
	if low := rules.Judge(one(39), nil, new(one(50))); *low[0].Beyond {
		t.Errorf("1 HU is within 2: %+v", low)
	}
	if low := rules.Judge(one(39), nil, new(one(60))); !*low[0].Beyond {
		t.Errorf("11 HU more than allowed: %+v", low)
	}
	if len(low) != 1 || low[0].Part != "" || len(low[0].Reasons) != 2 || low[0].Suggestion != SuggestLowLiver {
		t.Errorf("%+v", low)
	}
}

// A part of the liver that is less dense is named by the side of the patient.
func TestTissueOfAnUnevenLiver(t *testing.T) {
	corner := phantom.Ellipsoid{Centre: [3]float64{-150, -55, 100}, Radius: [3]float64{105, 150, 100}}
	_, parts, err := structure(t, Other, liverOf(58, drawn{corner, 25}), phantom.Liver, -300, 1500).Tissue(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	low := LiverRules{40, 10, 10}.Judge(Tissue{MeanHU: 50}, parts, nil)
	if len(low) != 1 || low[0].Part != "upperRight" {
		t.Errorf("%+v in %+v", low, parts)
	}
}

func TestTissueOfTooLittle(t *testing.T) {
	small := structure(t, Other, draw(phantom.Plain(), drawn{ball(-60, -55, 20, 7), 300}), phantom.Liver, 250, 500)
	if tissue, parts, err := small.Tissue(t.Context()); err != nil || tissue.VolumeMl != 0 || len(parts) != 0 {
		t.Errorf("%+v %+v %v", tissue, parts, err)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := small.Tissue(stopped); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if low := (LiverRules{40, 10, 10}).Judge(Tissue{MeanHU: 50}, []TissuePart{{Name: "upperLeft"}}, nil); len(low) != 0 {
		t.Errorf("one part has nothing beside it: %+v", low)
	}
}

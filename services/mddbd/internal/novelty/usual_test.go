package novelty

import (
	"context"
	"errors"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/register"
)

func TestLeaveOneOut(t *testing.T) {
	liver := describe(t, phantom.Plain(), phantom.Liver)
	marked := func(references []Reference) (part float64) {
		usual, err := LeaveOneOut(t.Context(), references)
		if err != nil || len(usual) == 0 || len(usual) > maxUsual+len(references) {
			t.Fatalf("%d scores, %v", len(usual), err)
		}
		for _, z := range usual {
			if z >= 5 {
				part += 1 / float64(len(usual))
			}
		}
		return part
	}
	even := Reference{Set: liver}
	for name, references := range map[string][]Reference{
		"one": {even}, "two": {even, even}, "two that are laid on a third": {
			{Set: liver, ToQuery: new(register.Identity())}, {Set: liver, ToQuery: new(register.Turning(register.Vec{0, 0, 0.01}, register.Vec{}))},
		},
	} {
		if part := marked(references); part > 0.03 {
			t.Errorf("%s: %g of an even liver looks unusual", name, part)
		}
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := LeaveOneOut(stopped, []Reference{even}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if all := sampled(liver, len(liver.Patches)); all != liver {
		t.Error("a small set was thinned out")
	}
	if few := sampled(liver, 10); len(few.Patches) > 10 || len(few.Patches) < 5 || len(liver.Patches) <= 10 {
		t.Errorf("%d cubes", len(few.Patches))
	}
}

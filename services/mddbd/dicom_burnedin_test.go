package main

import "testing"

func TestDicomBurnedInPolicy(t *testing.T) {
	yes, unknown := dicomBurnedInYesWarning, dicomBurnedInUnknownWarning
	for _, c := range []struct {
		policy  dicomBurnedInPolicy
		state   string
		want    string
		refused bool
		warning string
	}{
		{dicomBurnedInFlagged, "yes", "yes", true, yes},
		{dicomBurnedInFlagged, "unknown", "unknown", false, unknown},
		{dicomBurnedInFlagged, "no", "no", false, ""},
		{dicomBurnedInStrict, "yes", "yes", true, yes},
		{dicomBurnedInStrict, "unknown", "unknown", true, unknown},
		{dicomBurnedInStrict, "", "unknown", true, unknown},
		{dicomBurnedInStrict, "no", "no", false, ""},
		{dicomBurnedInAllow, "yes", "yes", false, ""},
		{dicomBurnedInAllow, "garbage", "unknown", false, ""},
		// A server that was never configured behaves as flagged.
		{"", "yes", "yes", true, yes},
		{"", "", "unknown", false, unknown},
	} {
		want := dicomBurnedInDecision{State: c.want, Refused: c.refused, Warning: c.warning}
		if got := c.policy.decide(c.state); got != want {
			t.Errorf("%q on %q: %+v, want %+v", c.policy, c.state, got, want)
		}
	}
}

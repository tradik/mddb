package main

import (
	"fmt"
	"strings"
)

// Burned-in annotation: identifying text that is part of the picture itself,
// which no change of the metadata removes. The file says yes, no, or - most
// often - nothing. MDDB_DICOM_BURNED_IN decides what an MCP client gets; the
// REST image goes to a signed-in reader of the collection and always carries
// the state, so the reader can be told.

// dicomBurnedInPolicy is the value of MDDB_DICOM_BURNED_IN.
type dicomBurnedInPolicy string

const (
	// dicomBurnedInFlagged refuses images the file marks and warns when the
	// file says nothing.
	dicomBurnedInFlagged dicomBurnedInPolicy = "flagged"
	// dicomBurnedInStrict serves only images the file declares free of text.
	dicomBurnedInStrict dicomBurnedInPolicy = "strict"
	// dicomBurnedInAllow serves every image without a remark.
	dicomBurnedInAllow dicomBurnedInPolicy = "allow"
)

// The states of a series, as its document stores them (dicom.Flag.String).
const (
	dicomBurnedInYes     = "yes"
	dicomBurnedInNo      = "no"
	dicomBurnedInUnknown = "unknown"
)

const (
	dicomBurnedInYesWarning     = "The source marks this image as containing burned-in text, which may identify a person."
	dicomBurnedInUnknownWarning = "The source does not say whether this image contains burned-in text, which may identify a person."
)

func parseDicomBurnedInPolicy(value string) (dicomBurnedInPolicy, error) {
	switch p := dicomBurnedInPolicy(strings.ToLower(value)); p {
	case dicomBurnedInFlagged, dicomBurnedInStrict, dicomBurnedInAllow:
		return p, nil
	}
	return dicomBurnedInFlagged, fmt.Errorf("%s must be flagged, strict or allow", dicomBurnedInEnv)
}

// dicomBurnedInDecision is what the policy says about one image.
type dicomBurnedInDecision struct {
	// State is yes, no or unknown.
	State string
	// Refused: an MCP client must not get the image. REST serves it anyway.
	Refused bool
	// Warning is the sentence that goes with the image, empty when there is
	// nothing to say.
	Warning string
}

// decide applies the policy to the stored state. Any state but yes and no
// counts as unknown, and a policy that was never set as flagged.
func (p dicomBurnedInPolicy) decide(state string) dicomBurnedInDecision {
	d := dicomBurnedInDecision{State: dicomBurnedInUnknown, Warning: dicomBurnedInUnknownWarning, Refused: p == dicomBurnedInStrict}
	switch state {
	case dicomBurnedInYes:
		d = dicomBurnedInDecision{State: dicomBurnedInYes, Warning: dicomBurnedInYesWarning, Refused: true}
	case dicomBurnedInNo:
		return dicomBurnedInDecision{State: dicomBurnedInNo}
	}
	if p == dicomBurnedInAllow {
		return dicomBurnedInDecision{State: d.State}
	}
	return d
}

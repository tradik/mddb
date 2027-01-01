package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// mddb-cli dicom organs: the server looks for all organs it knows in a CT series and
// stores a mask of each it finds.

// dicomOrganNames are the organs the server can find, as the help lists them.
const dicomOrganNames = `liver, spleen, leftKidney, rightKidney, gallbladder, stomach, pancreas (its body
and tail), urinaryBladder, leftPsoas, rightPsoas, leftLung, rightLung, leftRibs,
rightRibs, leftHipBone, rightHipBone, sacrum, leftFemoralHead and rightFemoralHead`

// dicomOrgansWait is longer than the server works on all organs.
const dicomOrgansWait = 7 * time.Minute

func newDicomOrgansCmd() *cobra.Command {
	var collection, prefer string
	var organs []string
	var replace bool
	cmd := &cobra.Command{
		Use:   "organs <series key> --collection <name>",
		Short: "Find all organs the server can find in a CT series",
		Long: `Ask the server to look for every organ it can find in an abdominal CT series and
to store a mask of each. A line says of every organ whether it was found, and if
not, why. The organs are ` + dicomOrganNames + `.

Organs that have a mask keep it, unless --replace is given. --organs looks for
some of them only. At the end the command lists structures the server does not
look for.

An organ that is not found can still be there, and a mask says nothing about
health.

  mddb-cli dicom organs dicom/1.2.3/4.5.6 -c scans
  mddb-cli dicom organs dicom/1.2.3/4.5.6 -c scans --organs pancreas,spleen`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			body := map[string]any{"collection": collection, "key": args[0]}
			if len(organs) > 0 {
				body["organs"] = organs
			}
			if prefer != "" {
				body["prefer"] = prefer
			}
			if replace {
				body["replace"] = true
			}
			ctx, cancel := context.WithTimeout(context.Background(), dicomOrgansWait)
			defer cancel()
			return dicomAnswerWithin(ctx, "/v1/dicom/organs", body, printDicomOrgans)
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the series (required)")
	cmd.Flags().StringSliceVar(&organs, "organs", nil, "Organs to look for, separated by commas (default: all)")
	cmd.Flags().StringVar(&prefer, "prefer", "", "builtin (the default) or segmenter, as for dicom segment")
	cmd.Flags().BoolVar(&replace, "replace", false, "Make masks that are there already again")
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

func printDicomOrgans(a map[string]any) {
	for _, item := range asList(a["organs"]) {
		fmt.Println(dicomOrganLine(asMap(item)))
	}
	for _, item := range asList(a["notLocated"]) {
		s := asMap(item)
		fmt.Printf("not looked for: %s\t%s\n", printable(asString(s["structure"])), printable(asString(s["reason"])))
	}
}

// dicomOrganLine describes what was found of an organ, in columns.
func dicomOrganLine(o map[string]any) string {
	line := []string{asString(o["organ"]), asString(o["status"])}
	if key := asString(o["maskKey"]); key != "" {
		volume := "volume unknown"
		if ml, ok := o["volumeMl"].(float64); ok {
			volume = dicomVolume(1000 * ml)
		}
		line = append(line, volume, key)
	}
	if confidence, ok := o["confidence"].(float64); ok {
		line = append(line, "confidence "+dicomNumber(confidence))
	}
	if o["incomplete"] == true {
		line = append(line, "the scan ends inside it")
	}
	if o["kept"] == true {
		line = append(line, "stored before")
	}
	if why := asString(o["message"]); why != "" {
		line = append(line, why)
	}
	for i := range line {
		line[i] = printable(line[i])
	}
	return strings.Join(line, "\t")
}

// printDicomPancreas shows what a review measured in a mask of the pancreas, nothing
// for another organ.
func printDicomPancreas(p map[string]any) {
	if len(p) == 0 {
		return
	}
	line := fmt.Sprintf("pancreas\tbody %s mm\ttail %s mm\tmean %s HU",
		dicomNumber(p["bodyThicknessMm"]), dicomNumber(p["tailThicknessMm"]), dicomNumber(p["meanHu"]))
	if d, ok := p["pancreasMinusSpleenHu"]; ok {
		line += "\tpancreas minus spleen " + dicomNumber(d) + " HU"
		if asMap(p["beyondMeasurementError"])["pancreasMinusSpleenHu"] == false {
			line += " (within the measurement error)"
		}
	}
	fmt.Println(line)
	for _, caveat := range asList(p["caveats"]) {
		fmt.Println("  note:", printable(asString(caveat)))
	}
}

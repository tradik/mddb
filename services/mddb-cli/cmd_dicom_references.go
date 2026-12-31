package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
)

// mddb-cli dicom references: the published values the server sets measurements
// beside, and how the other commands print them.

func newDicomReferencesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "references",
		Short: "Published reference values for measurements",
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "List the reference values the server uses",
		Long: `List every entry of the server's table: its id, the measurement, the study and
the people it measured. The ids go into --references of the commands that measure.

  mddb-cli dicom references list`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			raw, err := askImaging(context.Background(), http.MethodGet, "/v1/dicom/references", nil)
			if err != nil {
				return err
			}
			return dicomShow(raw, printDicomReferenceTable)
		},
	}
	cmd.AddCommand(list)
	return cmd
}

func printDicomReferenceTable(a map[string]any) {
	for _, item := range asList(a["entries"]) {
		e := asMap(item)
		study := asMap(e["study"])
		people := asMap(study["population"])
		fmt.Printf("%s\t%s, %s\t%s\t%s\tn = %s, %s\n", printable(asString(e["id"])), printable(asString(e["measurement"])), printable(asString(e["place"])),
			printable(asString(e["unit"])), dicomCitation(study["citation"]), dicomNumber(people["n"]), printable(asString(people["description"])))
	}
	fmt.Println("note:", printable(asString(a["statement"])))
}

// dicomCitation is a publication in short, with its DOI.
func dicomCitation(v any) string {
	c := asMap(v)
	first, _, _ := strings.Cut(asString(c["authors"]), ",")
	return fmt.Sprintf("%s %s, doi:%s", printable(first), dicomNumber(c["year"]), printable(asString(c["doi"])))
}

const dicomReferencesHelp = "Published values to set the measurements beside: all, none, or ids from \"dicom references list\" with commas between them"

// dicomReferencesWanted is the value of --references for the API, nil for the
// default.
func dicomReferencesWanted(value string) any {
	switch value {
	case "", "all":
		return nil
	case "none":
		return false
	}
	return strings.Split(value, ",")
}

// printDicomReferences prints how measurements stand to the published values.
func printDicomReferences(list any) {
	assessments := asList(list)
	for _, item := range assessments {
		a := asMap(item)
		m := asMap(a["measurement"])
		value := asMap(m["value"])
		fmt.Printf("published values for %s, %s\t%s%s\n", printable(asString(m["name"])), printable(asString(m["place"])), dicomNumber(value["value"]), dicomError(value["uncertainty"]))
		for _, r := range asList(a["results"]) {
			printDicomReference(asMap(r))
		}
	}
	if len(assessments) > 0 {
		fmt.Println("note:", printable(asString(asMap(assessments[0])["statement"])))
	}
}

func printDicomReference(r map[string]any) {
	study := asMap(r["study"])
	people := asMap(study["population"])
	fmt.Printf("  %s\t%s\tn = %s, %s\n", printable(asString(r["entryId"])), dicomCitation(study["citation"]), dicomNumber(people["n"]), printable(asString(people["description"])))
	if r["applicable"] != true {
		fmt.Println("    not applicable because", dicomTexts(r["reasons"], "; "))
		return
	}
	if p := asMap(r["percentile"]); p != nil {
		fmt.Printf("    percentile %s, by the error of the measurement %s to %s\n", dicomRank(p["value"]), dicomRank(p["low"]), dicomRank(p["high"]))
	}
	if e := asMap(r["range"]); e != nil {
		fmt.Printf("    range of the group %s to %s %s, the value is %s\n", dicomMaybe(e["from"], ""), dicomMaybe(e["to"], ""), printable(asString(r["unit"])),
			printable(asString(e["side"])))
	}
	for _, item := range asList(r["cutOffs"]) {
		c := asMap(item)
		fmt.Printf("    %s the published limit of %s %s, set against %s\n", printable(asString(c["side"])), dicomNumber(c["value"]), printable(asString(r["unit"])), printable(asString(c["derivedAgainst"])))
	}
	fmt.Printf("    definition: %s\n", printable(asString(r["definition"])))
	if notes := dicomTexts(r["notes"], "; "); notes != "" {
		fmt.Println("    notes:", notes)
	}
}

// dicomRank is a percentile, or the outermost known one a value lies beyond.
func dicomRank(v any) string {
	r := asMap(v)
	return strings.TrimSpace(printable(asString(r["edge"])) + " " + dicomNumber(r["percent"]))
}

func dicomTexts(list any, between string) string {
	var out []string
	for _, item := range asList(list) {
		out = append(out, printable(asString(item)))
	}
	return strings.Join(out, between)
}

package main

import (
	"context"
	"fmt"
	"net/url"

	"github.com/spf13/cobra"
)

// mddb-cli dicom card: everything known about a subject, sorted by what it is
// about.

func newDicomCardCmd() *cobra.Command {
	var collection, subject string
	var deidentify bool
	cmd := &cobra.Command{
		Use:   "card --collection <name> --subject <id>",
		Short: "Show the patient card of a subject",
		Long: `Show the facts about a patient, each study with what was measured and noted, the
clinical events, the results of other examinations by type, and the values of each
examination over time. --deidentify leaves out keys, the subject, dates, typed
text and user names.

  mddb-cli dicom card -c scans --subject case-17`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			query := url.Values{"collection": {collection}, "subjectId": {subject}}
			if deidentify {
				query.Set("deidentify", "true")
			}
			ctx, cancel := context.WithTimeout(context.Background(), dicomReportWait)
			defer cancel()
			return dicomFetch(ctx, "/v1/dicom/card", query, printDicomCard)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	cmd.Flags().BoolVar(&deidentify, "deidentify", false, "Leave out keys, the subject, dates, typed text and user names")
	return cmd
}

func printDicomCard(a map[string]any) {
	for _, list := range []string{"facts", "flags"} {
		for _, item := range asList(a[list]) {
			f := asMap(item)
			fmt.Println("fact\t" + dicomFactLine(f, map[string]string{asString(f["fact"]): asString(f["unit"])}) + "\t" + printable(asString(f["source"])))
		}
	}
	for _, item := range asList(a["studies"]) {
		printCardStudy(asMap(item))
	}
	printCardEntries("", a["events"])
	for _, item := range asList(a["results"]) {
		printCardResults(asMap(item))
	}
	for _, list := range []string{"notes", "decisions", "conclusions", "explanations", "calculations"} {
		printCardEntries("", a[list])
	}
}

// printCardStudy prints a study with its organs, its findings and the notes about it.
func printCardStudy(study map[string]any) {
	printCardEntry("", study)
	for _, o := range asList(study["organs"]) {
		organ := asMap(o)
		line := "  organ " + printable(asString(organ["organ"])) + "\t" + printable(asString(organ["state"]))
		if ml, ok := organ["volumeMl"].(float64); ok {
			line += "\t" + dicomVolume(1000*ml)
		}
		fmt.Println(line)
	}
	for _, f := range asList(study["findings"]) {
		finding := asMap(f)
		fmt.Println("  " + dicomColumns(asString(finding["ref"])+" "+asString(finding["kind"])+" "+asString(finding["organ"])) + "\t" + dicomFindingAt(finding))
	}
	printCardEntries("  ", study["notes"])
}

// printCardResults prints the results of one examination and its values over time.
func printCardResults(group map[string]any) {
	fmt.Println(printable(asString(group["examination"])))
	printCardEntries("  ", group["entries"])
	for _, s := range asList(group["series"]) {
		series := asMap(s)
		line := "  over time\t" + dicomColumns(asString(series["name"]), asString(series["unit"]))
		for _, p := range asList(series["points"]) {
			point := asMap(p)
			line += "\t" + dicomHistoryDay(point) + " " + dicomNumber(point["value"])
		}
		fmt.Println(line)
	}
}

func printCardEntries(indent string, list any) {
	for _, item := range asList(list) {
		printCardEntry(indent, asMap(item))
	}
}

// printCardEntry prints an entry and the notes about it.
func printCardEntry(indent string, e map[string]any) {
	kind := asString(e["type"])
	fmt.Println(indent + dicomHistoryDay(e) + "\t" + printable(kind) + "\t" + dicomHistoryWords(kind, asMap(e[kind])))
	if kind != "study" { // its notes come after its measurements
		printCardEntries(indent+"  ", e["notes"])
	}
}

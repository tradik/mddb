package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

// mddb-cli dicom history: the studies of a subject, what clinicians entered, and
// each finding over the dates.

func newDicomHistoryCmd() *cobra.Command {
	var collection, subject string
	var deidentify bool
	cmd := &cobra.Command{
		Use:   "history --collection <name> --subject <id>",
		Short: "Show the history of a subject",
		Long: `Show the studies, clinical events, decisions and stored calculations of a subject
in order of date, then each organ and each finding over the dates.

The history lists what is stored and measures nothing. A date is notAnalysed where
no analysis was run. --deidentify leaves out keys, the subject, dates, notes and
user names.

  mddb-cli dicom history -c scans --subject case-17`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			query := url.Values{"collection": {collection}, "subjectId": {subject}}
			if deidentify {
				query.Set("deidentify", "true")
			}
			ctx, cancel := context.WithTimeout(context.Background(), dicomReportWait)
			defer cancel()
			return dicomFetch(ctx, "/v1/dicom/history", query, printDicomHistory)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	cmd.Flags().BoolVar(&deidentify, "deidentify", false, "Leave out keys, the subject, dates, notes and user names")
	return cmd
}

func printDicomHistory(a map[string]any) {
	for _, item := range asList(a["entries"]) {
		e := asMap(item)
		kind := asString(e["type"])
		fmt.Println(dicomHistoryDay(e) + "\t" + printable(kind) + "\t" + dicomHistoryWords(kind, asMap(e[kind])))
	}
	for _, item := range asList(a["organs"]) {
		o := asMap(item)
		for _, date := range asList(o["dates"]) {
			d := asMap(date)
			line := "organ " + printable(asString(o["organ"])) + "\t" + dicomHistoryDay(d) + "\t" + printable(asString(d["state"]))
			if ml, ok := d["volumeMl"].(float64); ok {
				line += "\t" + dicomVolume(1000*ml)
			}
			if d["meanHu"] != nil {
				line += "\tmean " + dicomNumber(d["meanHu"]) + " HU"
			}
			fmt.Println(line)
		}
	}
	for _, item := range asList(a["findings"]) {
		f := asMap(item)
		name := printable(strings.TrimSpace(asString(f["ref"]) + " " + asString(f["kind"]) + " " + asString(f["organ"])))
		for _, date := range asList(f["dates"]) {
			fmt.Println(name + "\t" + dicomFindingAt(asMap(date)))
		}
	}
	if a["truncated"] == true {
		fmt.Printf("the oldest of the %s studies are left out\n", dicomNumber(a["studiesTotal"]))
	}
}

// dicomFindingAt is what one date shows of a finding.
func dicomFindingAt(d map[string]any) string {
	line := dicomHistoryDay(d) + "\t" + printable(asString(d["state"]))
	if reason := asString(d["reason"]); reason != "" {
		line += " (" + printable(reason) + ")"
	}
	for _, m := range []struct{ field, before, unit string }{
		{"maxDiameterMm", "", " mm"}, {"coreHu", "core ", " HU"}, {"peakHu", "peak ", " HU"},
	} {
		if d[m.field] != nil {
			line += "\t" + m.before + dicomNumber(d[m.field]) + m.unit
		}
	}
	return line
}

// dicomHistoryDay is a date, or the days since the first one when dates are left
// out.
func dicomHistoryDay(m map[string]any) string {
	for _, field := range []string{"date", "studyDate"} {
		if date := asString(m[field]); date != "" {
			return printable(date)
		}
	}
	if m["daysFromFirst"] == nil {
		return "no date"
	}
	return "day " + dicomNumber(m["daysFromFirst"])
}

// dicomHistoryWords is what an entry says beside its date.
func dicomHistoryWords(kind string, m map[string]any) string {
	if kind == "event" {
		return dicomEventWords(m)
	}
	var words []string
	for _, field := range []string{"modality", "bodyPart", "status", "findingRef", "scenario", "organ", "language", "key"} {
		if text := asString(m[field]); text != "" {
			words = append(words, printable(text))
		}
	}
	place := asMap(m["place"])
	for _, field := range []string{"analysis", "name", "state"} {
		if text := asString(place[field]); text != "" {
			words = append(words, printable(text))
		}
	}
	for _, item := range asList(m["explanations"]) {
		x := asMap(item)
		words = append(words, printable(asString(x["name"]))+" "+dicomShare(x))
	}
	for _, why := range asList(m["outdated"]) {
		words = append(words, "outdated: "+printable(asString(why)))
	}
	return strings.Join(words, "\t")
}

// dicomShare is a probability with its range in percent.
func dicomShare(m map[string]any) string {
	span := fmt.Sprintf("%.0f to %.0f %%", 100*asFloat(m["low"]), 100*asFloat(m["high"]))
	if value, ok := m["value"].(float64); ok {
		return fmt.Sprintf("%.0f %% (%s)", 100*value, span)
	}
	return span
}

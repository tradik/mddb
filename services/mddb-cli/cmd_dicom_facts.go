package main

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// mddb-cli dicom facts: what a clinician states about a patient, such as the
// height, which a report needs beside the measurements.

func newDicomFactsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "facts",
		Short: "Show, set and delete facts about a patient",
	}
	cmd.AddCommand(newDicomFactsShowCmd(), newDicomFactsSetCmd(),
		newDicomEntryRemoveCmd("fact", "facts delete", "dicom/facts/0123456789abcdef"))
	return cmd
}

func newDicomFactsShowCmd() *cobra.Command {
	var collection, subject string
	var versions, needed bool
	cmd := &cobra.Command{
		Use:   "show --collection <name> --subject <id>",
		Short: "Show the facts about a patient",
		Long: `Show the facts that clinicians entered and those that the files of the studies
state. An entered fact comes with its key. --versions also shows the earlier versions of each entered fact. --needed
shows the missing facts instead, with the values of a report that need them.

  mddb-cli dicom facts show -c scans --subject case-17
  mddb-cli dicom facts show -c scans --subject case-17 --needed`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			query := url.Values{"collection": {collection}, "subjectId": {subject}}
			if needed {
				return dicomFetch(context.Background(), "/v1/dicom/facts/needed", query, printDicomFactsNeeded)
			}
			if versions {
				query.Set("history", "true")
			}
			return dicomFetch(context.Background(), "/v1/dicom/facts", query, printDicomFacts)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	cmd.Flags().BoolVar(&versions, "versions", false, "Also show the earlier versions of each fact")
	cmd.Flags().BoolVar(&needed, "needed", false, "Show the missing facts")
	cmd.MarkFlagsMutuallyExclusive("versions", "needed")
	return cmd
}

func newDicomFactsSetCmd() *cobra.Command {
	var collection, subject string
	cmd := &cobra.Command{
		Use:   "set --collection <name> --subject <id> <fact>=<value>[@<date or year>]...",
		Short: "Set facts about a patient",
		Long: `Set facts about a patient who has at least one study. A height, a weight or a
waist needs the day it was taken, @YYYY-MM-DD. After an operation or a diagnosis
the year can follow, @YYYY. A fact that is there already is changed.

The facts are patientSex (F, M or O), patientBirthYear, patientHeightM,
patientWeightKg and patientWaistCm; singleKidney, kidneySurgery,
gallbladderRemoved, spleenRemoved, spineSurgery, vascularGraft, stoneDisease,
diabetes and longTermSteroids (yes, no or unknown); and smoking (never, former,
current or unknown).

  mddb-cli dicom facts set -c scans --subject case-17 patientSex=F \
    patientBirthYear=1970 patientHeightM=1.65@2024-05-01 spleenRemoved=yes@2015`,
		Args:         cobra.MinimumNArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			facts := make([]map[string]any, len(args))
			for i, arg := range args {
				fact, err := parseDicomFact(arg)
				if err != nil {
					return err
				}
				facts[i] = fact
			}
			return dicomAnswer("/v1/dicom/facts/set", map[string]any{"collection": collection, "subjectId": subject, "facts": facts}, printDicomFacts)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	return cmd
}

// parseDicomFact reads <fact>=<value>[@<date or year>]. The server knows which
// facts and values there are.
func parseDicomFact(arg string) (map[string]any, error) {
	name, value, _ := strings.Cut(arg, "=")
	value, when, dated := strings.Cut(value, "@")
	if name == "" || value == "" || dated && when == "" {
		return nil, fmt.Errorf("%q is not a fact; write <fact>=<value> or <fact>=<value>@<date or year>", arg)
	}
	fact := map[string]any{"fact": name}
	if number, err := strconv.ParseFloat(value, 64); err == nil {
		fact["value"] = number
	} else {
		fact["answer"] = value
	}
	if year, err := strconv.Atoi(when); err == nil {
		fact["year"] = year
	} else if dated {
		fact["date"] = when
	}
	return fact, nil
}

func printDicomFacts(a map[string]any) {
	units := map[string]string{}
	for _, item := range asList(a["kinds"]) {
		kind := asMap(item)
		units[asString(kind["fact"])] = asString(kind["unit"])
	}
	for _, item := range asList(a["facts"]) {
		f := asMap(item)
		from := printable(asString(f["source"]))
		if study := asString(f["studyKey"]); study != "" {
			from += " " + printable(study)
		}
		if key := asString(f["key"]); key != "" {
			from += "\t" + printable(key)
		}
		fmt.Println(dicomFactLine(f, units) + "\t" + from)
		for _, version := range asList(f["versions"]) {
			fmt.Println("  earlier:\t" + dicomFactLine(asMap(version), units))
		}
	}
}

func dicomFactLine(f map[string]any, units map[string]string) string {
	name := asString(f["fact"])
	value := asString(f["answer"])
	if number, ok := f["value"].(float64); ok {
		// not rounded: a height has two decimals
		value = strings.TrimSpace(strconv.FormatFloat(number, 'f', -1, 64) + " " + units[name])
	}
	words := []string{name, value}
	if date := asString(f["date"]); date != "" {
		words = append(words, date)
	}
	if year, ok := f["year"].(float64); ok {
		words = append(words, strconv.Itoa(int(year)))
	}
	return dicomColumns(words...)
}

func dicomColumns(words ...string) string {
	for i := range words {
		words[i] = printable(words[i])
	}
	return strings.Join(words, "\t")
}

func printDicomFactsNeeded(a map[string]any) {
	for _, item := range asList(a["needed"]) {
		need := asMap(item)
		line := dicomColumns(asString(need["fact"]), asString(need["question"]))
		if unlocks := asList(need["unlocks"]); len(unlocks) > 0 {
			names := make([]string, len(unlocks))
			for i := range unlocks {
				names[i] = printable(asString(unlocks[i]))
			}
			line += "\tfor " + strings.Join(names, ", ")
		}
		fmt.Println(line)
		for _, study := range asList(need["studies"]) {
			fmt.Println("  no value near the study of " + dicomColumns(asString(asMap(study)["studyDate"]), asString(asMap(study)["key"])))
		}
	}
}

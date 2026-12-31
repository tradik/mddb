package main

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// mddb-cli dicom results: the results of other examinations, such as a blood test,
// as a clinician enters them. They are clinical events of the kind result.

func newDicomResultsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "results",
		Short: "List, add and remove the results of other examinations",
	}
	cmd.AddCommand(newDicomResultsListCmd(), newDicomResultsAddCmd(), newDicomEntryRemoveCmd("result", "results remove", dicomEventExample))
	return cmd
}

func newDicomResultsListCmd() *cobra.Command {
	var collection, subject string
	cmd := &cobra.Command{
		Use:   "list --collection <name> --subject <id>",
		Short: "List the results of other examinations of a subject",
		Long: `List the results entered for a subject, in order of date.

  mddb-cli dicom results list -c scans --subject case-17`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			query := url.Values{"collection": {collection}, "subjectId": {subject}, "kind": {"result"}}
			return dicomFetch(context.Background(), "/v1/dicom/events", query, printDicomEvents)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	return cmd
}

func newDicomResultsAddCmd() *cobra.Command {
	var collection, subject string
	var items []string
	cmd := &cobra.Command{
		Use:   "add --collection <name> --subject <id> --date <date> --examination <type>",
		Short: "Add the result of another examination",
		Long: `Add a result to a subject that has at least one study. It has values, one --item
for each, or the conclusion of a report, or both.

The examinations are blood, urine, urine24h, stoneComposition, histology,
ultrasound, xray, mri, densitometry, endoscopy, ecg, echocardiography and other.

An item is <name>=<value> [unit][,<low>..<high>][,<flag>]. The range is the one
printed on the result, and the flag, low, normal, high or unknown, how the
laboratory marked the value. Text that is no number is kept as it is.

  mddb-cli dicom results add -c scans --subject case-17 --date 2024-05-02 \
    --examination blood --item "creatinine=95.5 µmol/L,60..90,high"
  mddb-cli dicom results add -c scans --subject case-17 --date 2024-06 \
    --examination ultrasound --organ leftKidney --conclusion "No stone seen."`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			body := dicomEntryBody(cmd, collection, subject)
			body["kind"] = "result"
			var parsed []map[string]any
			for _, text := range items {
				item, err := parseDicomItem(text)
				if err != nil {
					return err
				}
				parsed = append(parsed, item)
			}
			if len(parsed) > 0 {
				body["items"] = parsed
			}
			return dicomAnswer("/v1/dicom/events/add", body, printDicomEvent)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	dicomEntryFlags(cmd, "date", "examination", "conclusion", "organ", "side", "finding", "study", "event", "note")
	cmd.Flags().StringArrayVar(&items, "item", nil, "A value of the result; can be repeated")
	_ = cmd.MarkFlagRequired("date")
	_ = cmd.MarkFlagRequired("examination")
	return cmd
}

var dicomItemFlags = []string{"low", "normal", "high", "unknown"}

// parseDicomItem reads <name>=<value> [unit][,<low>..<high>][,<flag>].
func parseDicomItem(text string) (map[string]any, error) {
	wrong := fmt.Errorf("%q is not an item; write <name>=<value> [unit][,<low>..<high>][,<flag>]", text)
	name, rest, _ := strings.Cut(text, "=")
	parts := strings.Split(rest, ",")
	stated := strings.TrimSpace(parts[0])
	if strings.TrimSpace(name) == "" || stated == "" {
		return nil, wrong
	}
	item := map[string]any{"name": strings.TrimSpace(name)}
	number, unit, _ := strings.Cut(stated, " ")
	if value, err := strconv.ParseFloat(number, 64); err == nil {
		item["value"] = value
		if unit != "" {
			item["unit"] = strings.TrimSpace(unit)
		}
	} else {
		item["text"] = stated
	}
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		low, high, isRange := strings.Cut(part, "..")
		switch {
		case slices.Contains(dicomItemFlags, part):
			item["flag"] = part
			continue
		case !isRange || low+high == "":
			return nil, wrong
		}
		for field, bound := range map[string]string{"low": low, "high": high} {
			if bound == "" {
				continue
			}
			value, err := strconv.ParseFloat(bound, 64)
			if err != nil {
				return nil, wrong
			}
			item[field] = value
		}
	}
	return item, nil
}

// dicomItemWords is an item as it is printed.
func dicomItemWords(i map[string]any) string {
	exact := func(field string) string {
		if number, ok := i[field].(float64); ok {
			return strconv.FormatFloat(number, 'f', -1, 64)
		}
		return ""
	}
	text := asString(i["name"]) + " " + exact("value") + asString(i["text"])
	if unit := asString(i["unit"]); unit != "" {
		text += " " + unit
	}
	if low, high := exact("low"), exact("high"); low+high != "" {
		text += " (" + low + ".." + high + ")"
	}
	if flag := asString(i["flag"]); flag != "" {
		text += " " + flag
	}
	return printable(text)
}

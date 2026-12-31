package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

// mddb-cli dicom events: what a clinician enters about a subject beside the
// scans, such as a treatment or a laboratory value.

func newDicomEventsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "events",
		Short: "List, add and remove the clinical events of a subject",
	}
	cmd.AddCommand(newDicomEventsListCmd(), newDicomEventsAddCmd(), newDicomEntryRemoveCmd("event", "events remove", dicomEventExample))
	return cmd
}

// dicomSubjectFlags adds the two flags that name a subject.
func dicomSubjectFlags(cmd *cobra.Command, collection, subject *string) {
	cmd.Flags().StringVarP(collection, "collection", "c", "", "Collection of the subject's studies (required)")
	cmd.Flags().StringVar(subject, "subject", "", "Subject the server knows the studies under (required)")
	_ = cmd.MarkFlagRequired("collection")
	_ = cmd.MarkFlagRequired("subject")
}

// dicomFetch asks for something to read and prints the answer.
func dicomFetch(ctx context.Context, path string, query url.Values, show func(map[string]any)) error {
	raw, err := askImaging(ctx, http.MethodGet, path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	return dicomShow(raw, show)
}

func newDicomEventsListCmd() *cobra.Command {
	var collection, subject string
	var versions bool
	cmd := &cobra.Command{
		Use:   "list --collection <name> --subject <id>",
		Short: "List the clinical events of a subject",
		Long: `List what clinicians entered about a subject, in order of date. --versions also
lists the earlier versions of each event.

  mddb-cli dicom events list -c scans --subject case-17`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			query := url.Values{"collection": {collection}, "subjectId": {subject}}
			if versions {
				query.Set("history", "true")
			}
			return dicomFetch(context.Background(), "/v1/dicom/events", query, printDicomEvents)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	cmd.Flags().BoolVar(&versions, "versions", false, "Also list the earlier versions of each event")
	return cmd
}

func newDicomEventsAddCmd() *cobra.Command {
	var collection, subject string
	var value float64
	cmd := &cobra.Command{
		Use:   "add --collection <name> --subject <id> --date <date> --kind <kind>",
		Short: "Add a clinical event to a subject",
		Long: `Add an event to a subject that has at least one study. The date is YYYY-MM-DD, or
YYYY-MM or YYYY when no more is known.

The kinds are shockWave, ureteroscopy, percutaneous, spontaneousPassage, none (no
treatment), symptom, procedure, laboratory, medication, diagnosisByClinician, note
and other. A laboratory event needs --test, and --value needs --unit. --study and
--event name what a note is about. "dicom results add" enters the result of
another examination.

  mddb-cli dicom events add -c scans --subject case-17 --date 2023-03-14 \
    --kind shockWave --side left --organ kidney --cleared unknown
  mddb-cli dicom events add -c scans --subject case-17 --date 2023-05 \
    --kind laboratory --test uricAcid --value 6.1 --unit mg/dL
  mddb-cli dicom events add -c scans --subject case-17 --date 2023-06-02 \
    --kind note --study dicom/2.25.1001 --note "No pain since the treatment."`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			body := dicomEntryBody(cmd, collection, subject)
			if cmd.Flags().Changed("value") {
				body["value"] = value
			}
			return dicomAnswer("/v1/dicom/events/add", body, printDicomEvent)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	dicomEntryFlags(cmd, "date", "kind", "side", "organ", "finding", "study", "event", "cleared", "test", "unit", "note")
	cmd.Flags().Float64Var(&value, "value", 0, "Result of the laboratory test")
	_ = cmd.MarkFlagRequired("date")
	_ = cmd.MarkFlagRequired("kind")
	return cmd
}

// dicomEventFlags are the flags with text, and the fields they fill.
var dicomEventFlags = map[string]struct{ name, usage string }{
	"date":    {"date", "Date as YYYY-MM-DD, YYYY-MM or YYYY (required)"},
	"kind":    {"kind", "Kind of the event (required)"},
	"side":    {"side", "Side: left, right or both"},
	"organ":   {"organ", "Organ, such as kidney or leftKidney"},
	"finding": {"finding", "Key of the finding or the mask it belongs to"},
	"cleared": {"clearedConfirmedByImaging", "Whether a scan after a treatment showed no stone: yes, no or unknown"},
	"test":    {"test", "Laboratory test, such as creatinine"},
	"unit":    {"unit", "Unit of the value, such as mg/dL"},
	"note":    {"note", "Free text, at most 2000 characters"},
	"study":   {"study", "Key of the study it belongs to"},
	"event":   {"event", "Key of the event it belongs to"},

	"examination": {"examination", "Type of the examination, such as blood (required)"},
	"conclusion":  {"conclusion", "Conclusion of the report, at most 5000 characters"},
}

func dicomEntryFlags(cmd *cobra.Command, names ...string) {
	for _, name := range names {
		cmd.Flags().String(name, "", dicomEventFlags[name].usage)
	}
}

// dicomEntryBody has the fields whose flags were given.
func dicomEntryBody(cmd *cobra.Command, collection, subject string) map[string]any {
	body := map[string]any{"collection": collection, "subjectId": subject}
	for flag, field := range dicomEventFlags {
		if given := cmd.Flags().Lookup(flag); given != nil && given.Value.String() != "" {
			body[field.name] = given.Value.String()
		}
	}
	return body
}

const dicomEventExample = "dicom/events/0123456789abcdef"

// newDicomEntryRemoveCmd removes what a clinician entered: an event, or a result,
// which is one too, a fact, or an attachment. command is the group with the verb.
func newDicomEntryRemoveCmd(what, command, example string) *cobra.Command {
	var collection string
	group, verb, _ := strings.Cut(command, " ")
	route := group
	if group == "results" {
		route = "events"
	}
	long := "Remove one " + what + " with all its earlier versions. The list prints the key."
	if group == "attachments" {
		long = "Remove one attachment. The event stays. \"dicom events list\" prints the key."
	}
	cmd := &cobra.Command{
		Use:          verb + " <key> --collection <name>",
		Short:        "Remove one " + what,
		Long:         long + "\n\n  mddb-cli dicom " + command + " " + example + " -c scans",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			return dicomAnswer("/v1/dicom/"+route+"/delete", map[string]any{"collection": collection, "key": args[0]}, func(a map[string]any) {
				fmt.Println("removed", printable(asString(a["deleted"])))
			})
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the "+what+" (required)")
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

// dicomShow prints an answer: as it came with --json, else through show.
func dicomShow(raw []byte, show func(map[string]any)) error {
	if outputJSON {
		fmt.Println(printableJSON(raw))
		return nil
	}
	var answer map[string]any
	if err := json.Unmarshal(raw, &answer); err != nil {
		return fmt.Errorf("the server's answer is not JSON: %w", err)
	}
	show(answer)
	for _, caveat := range asList(answer["caveats"]) {
		fmt.Println("note:", printable(asString(caveat)))
	}
	if text := asString(answer["disclaimer"]); text != "" {
		fmt.Println(printable(text))
	}
	return nil
}

func printDicomEvents(a map[string]any) {
	for _, item := range asList(a["events"]) {
		e := asMap(item)
		printDicomEvent(e)
		for _, file := range asList(e["attachments"]) {
			fmt.Println("  attached:\t" + dicomAttachmentLine(asMap(file)))
		}
		for _, version := range asList(e["versions"]) {
			fmt.Println("  earlier:\t" + dicomEventLine(asMap(version)))
		}
	}
}

func printDicomEvent(e map[string]any) {
	fmt.Println(printable(asString(e["key"])) + "\t" + dicomEventLine(e))
}

// dicomEventLine is the date of an event and what happened.
func dicomEventLine(e map[string]any) string {
	return printable(asString(e["date"])) + "\t" + dicomEventWords(e)
}

// dicomEventWords is what happened, without the date.
func dicomEventWords(e map[string]any) string {
	words := []string{printable(asString(e["kind"]))}
	for _, field := range []string{"side", "organ"} {
		if text := asString(e[field]); text != "" {
			words = append(words, printable(text))
		}
	}
	if cleared := asString(e["clearedConfirmedByImaging"]); cleared != "" {
		words = append(words, "cleared on a scan: "+printable(cleared))
	}
	if test := asString(e["test"]); test != "" {
		line := printable(test)
		if e["value"] != nil {
			line += " " + dicomNumber(e["value"]) + " " + printable(asString(e["unit"]))
		}
		words = append(words, line)
	}
	if examination := asString(e["examination"]); examination != "" {
		words = append(words, printable(examination))
	}
	for _, item := range asList(e["items"]) {
		words = append(words, dicomItemWords(asMap(item)))
	}
	if conclusion := asString(e["conclusion"]); conclusion != "" {
		words = append(words, "conclusion: "+printable(conclusion))
	}
	if note := asString(e["note"]); note != "" {
		words = append(words, "note: "+printable(note))
	}
	return strings.Join(words, "\t")
}

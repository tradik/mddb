package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// mddb-cli dicom report: what the server measured about a study.

// dicomReportWait is longer than the minute the server allows itself for a
// report.
const (
	dicomReportWait = 90 * time.Second
	// dicomMissingWait is the same for one that measures the missing dates first.
	dicomMissingWait = 8 * time.Minute
)

func newDicomReportCmd() *cobra.Command {
	var collection, reference, references string
	var deidentify, missing bool
	cmd := &cobra.Command{
		Use:   "report <study key> --collection <name>",
		Short: "Print everything measured about a study",
		Long: `Print the report of a study: how it was scanned, each organ that has a mask,
the findings with the decisions about them, and the changes since earlier dates.
Every number has its error, and the report explains its terms.

It is plain text; with --json it is the JSON the API gives. --deidentify leaves
out keys, the subject and dates. The report is not a diagnosis.

The spine, the aorta, the body, the abdominal wall, the bowel, the vessels, the
appendix and the attachments of tendons are in the report where they were measured.
--measure-missing measures them first in every study of the subject up to this
one, which takes up to 5 minutes. Ask again when a date is still missing.

  mddb-cli dicom report dicom/1.2.3 -c scans
  mddb-cli dicom report dicom/1.2.3 -c scans --deidentify --json`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			query := url.Values{"collection": {collection}, "study": {args[0]}}
			if !outputJSON {
				query.Set("format", "text")
			}
			if deidentify {
				query.Set("deidentify", "true")
			}
			wait := dicomReportWait
			if missing {
				query.Set("measureMissing", "true")
				wait = dicomMissingWait
			}
			if reference != "" {
				query.Set("referenceCollection", reference)
			}
			switch wanted := dicomReferencesWanted(references).(type) {
			case bool:
				query.Set("references", "false")
			case []string:
				query.Set("references", strings.Join(wanted, ","))
			}
			ctx, cancel := context.WithTimeout(context.Background(), wait)
			defer cancel()
			raw, err := askImaging(ctx, http.MethodGet, "/v1/dicom/report?"+query.Encode(), nil)
			if err != nil {
				return err
			}
			if outputJSON {
				fmt.Println(printableJSON(raw))
				return nil
			}
			for line := range strings.Lines(string(raw)) {
				fmt.Println(printable(strings.TrimRight(line, "\n")))
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the study (required)")
	cmd.Flags().BoolVar(&deidentify, "deidentify", false, "Leave out keys, the subject and dates")
	cmd.Flags().BoolVar(&missing, "measure-missing", false, "Make the analyses of a whole series where that was not done")
	cmd.Flags().StringVar(&references, "references", "all", dicomReferencesHelp)
	cmd.Flags().StringVar(&reference, "reference-collection", "", "Collection with studies of other subjects to compare the organs with")
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	mddb "github.com/tradik/mddb/clients/go/mddb/v2"
)

// mddb-cli dicom: CT and X-ray studies for the server's dicom module. This
// file holds the command and the requests of an import; cmd_dicom_files.go finds the files
// and writes the upload, cmd_dicom_report.go reads the server's answers.

// dicomLang is the language of every DICOM document: the server generates
// the text, so an import with another one would store a second copy.
const dicomLang = "en_US"

func newDicomCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dicom",
		Short: "Import and examine CT and X-ray studies (DICOM)",
	}
	cmd.AddCommand(newDicomImportCmd(), newDicomSegmentCmd(), newDicomOrgansCmd(), newDicomReviewCmd(), newDicomReportCmd())
	cmd.AddCommand(newDicomAnalysisCmds()...)
	cmd.AddCommand(newDicomEventsCmd(), newDicomFactsCmd(), newDicomHistoryCmd(), newDicomHypothesesCmd())
	cmd.AddCommand(newDicomResultsCmd(), newDicomCardCmd(), newDicomReferencesCmd(), newDicomAttachmentsCmd())
	cmd.AddCommand(newDicomSegmenterCmd(), newDicomCurrentCmd())
	return cmd
}

// dicomTarget says where an import goes and what the caller states about it.
type dicomTarget struct {
	collection string
	subject    string
	bodyPart   string
}

// fields are the form fields of the upload, in the order they are sent.
// Optional ones are left out when empty.
func (t dicomTarget) fields() [][2]string {
	fields := [][2]string{{"collection", t.collection}, {"lang", dicomLang}}
	if t.subject != "" {
		fields = append(fields, [2]string{"subjectId", t.subject})
	}
	if t.bodyPart != "" {
		fields = append(fields, [2]string{"bodyPart", t.bodyPart})
	}
	return fields
}

func newDicomImportCmd() *cobra.Command {
	var target dicomTarget
	cmd := &cobra.Command{
		Use:   "import <directory|file.zip> --collection <name>",
		Short: "Import DICOM files from a directory or a ZIP",
		Long: `Send CT and X-ray files to the server, which stores one document per study and
one per series. A ZIP is sent as it is. A directory is read with everything
below it: a file is taken when its content is DICOM, whatever its name, and
symbolic links are not followed. A large directory goes in several requests,
and the server joins a series that arrives in parts. Importing the same files
again replaces them. While the server is busy with other imports, a request is
sent again after the time the server names, at most 6 times.

Local paths and file names are not sent. A problem with a file is shown here
with its local path.

  mddb-cli dicom import ./study --collection scans
  mddb-cli dicom import study.zip --collection scans --subject case-17 --body-part CHEST

--subject applies to every file of the run, so import one subject at a time
with it. It is required when the server has no MDDB_DICOM_PSEUDONYM_KEY.

The command fails when a series was not stored completely.`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			if err := runDicomImport(args[0], target); err != nil {
				return printableError{err}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&target.collection, "collection", "c", "", "Collection to import into (required)")
	cmd.Flags().StringVar(&target.subject, "subject", "", "Subject ID to store the studies under, for example a case number")
	cmd.Flags().StringVar(&target.bodyPart, "body-part", "", "Body part, for example CHEST, when the files do not say or say it wrong")
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

// runDicomImport sends the files at path and prints what the server made of
// them. After a failed request the rest is not sent; what the server stored
// before it is still printed.
func runDicomImport(path string, target dicomTarget) error {
	src, err := openDicomSource(path)
	if err != nil {
		return err
	}
	defer src.close()
	// Asked first, so nobody uploads gigabytes to be told the module is off.
	if err := checkDicomModule(target.collection); err != nil {
		return err
	}

	report := newDicomReport(src)
	batches := groupDicomFiles(src.files, dicomRequestBytes, dicomRequestFiles)
	for i, batch := range batches {
		fmt.Fprintf(os.Stderr, "sending request %d of %d: %d file(s), %.1f MiB\n",
			i+1, len(batches), len(batch), float64(dicomBytes(batch))/(1<<20))
		raw, sendErr := sendWhenFree(src, batch, target.fields())
		if sendErr == nil {
			sendErr = report.add(raw, batch)
		}
		if sendErr != nil {
			err = fmt.Errorf("request %d of %d: %w", i+1, len(batches), explainDicomError(sendErr))
			break
		}
	}
	report.print(target.collection)
	if err != nil {
		return err
	}
	return report.failure()
}

// checkDicomModule asks the server for a timeline of nobody. The answer to a
// server that can import is a refusal of the request (400), or of the read
// permission an importing key may lack; only an answer that rules out the
// import is an error.
func checkDicomModule(collection string) error {
	_, err := newClient().Do(context.Background(), http.MethodGet, "/v1/dicom/timeline?collection="+url.QueryEscape(collection), nil)
	var refused *mddb.APIError
	if errors.As(err, &refused) {
		switch {
		case refused.StatusCode == http.StatusNotFound, refused.StatusCode == http.StatusUnauthorized, dicomNeedsAuth(refused):
			return explainDicomError(err)
		}
		return nil
	}
	return err
}

// dicomRetries is how often a request is sent again to a server that is busy.
const dicomRetries = 6

// dicomWait is time.Sleep, a variable only so a test need not wait.
var dicomWait = time.Sleep

// sendWhenFree is sendDicomFiles for a server that runs a few imports at a
// time: when it answers 503 and says when to try again, the same files are sent
// again after that time.
func sendWhenFree(src *dicomSource, batch []dicomFile, fields [][2]string) ([]byte, error) {
	for retry := 1; ; retry++ {
		raw, err := sendDicomFiles(src, batch, fields)
		var refused *mddb.APIError
		if retry > dicomRetries || !errors.As(err, &refused) || refused.StatusCode != http.StatusServiceUnavailable || refused.RetryAfter == 0 {
			return raw, err
		}
		fmt.Fprintf(os.Stderr, "the server is busy: sending the request again in %s (%d of %d)\n", refused.RetryAfter, retry, dicomRetries)
		dicomWait(refused.RetryAfter)
	}
}

// sendDicomFiles uploads one batch, streamed from disk, and returns the
// server's answer. DoStream sets no timeout: a study takes as long as it
// takes.
func sendDicomFiles(src *dicomSource, batch []dicomFile, fields [][2]string) ([]byte, error) {
	body, contentType, stop := src.multipart(batch, fields)
	defer stop()
	rc, err := newClient().DoStream(context.Background(), http.MethodPost, "/v1/upload", contentType, body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

// dicomNeedsAuth reports the refusal of a server that runs without
// authentication and was not told to serve the module that way.
func dicomNeedsAuth(e *mddb.APIError) bool {
	return e.StatusCode == http.StatusForbidden && strings.Contains(e.Body, "MDDB_DICOM_ALLOW_NO_AUTH")
}

// explainDicomError adds to a refusal what the user can do about it. Any
// other error is returned as it is.
func explainDicomError(err error) error {
	var refused *mddb.APIError
	if !errors.As(err, &refused) {
		return err
	}
	body := strings.ToLower(refused.Body)
	var hint string
	switch code := refused.StatusCode; {
	case code == http.StatusNotFound, code == http.StatusNotImplemented:
		hint = "the server does not offer DICOM import: switch its dicom feature on (server 2.19.16 or later)"
	case code == http.StatusUnauthorized:
		hint = "the server needs a valid --api-key or --token"
	case dicomNeedsAuth(refused):
		hint = "the server runs without authentication and refuses medical images: enable authentication, or set MDDB_DICOM_ALLOW_NO_AUTH=true on the server"
	case code == http.StatusForbidden:
		hint = "the key or user needs write permission on the collection"
	case code == http.StatusRequestEntityTooLarge, code == http.StatusBadRequest && strings.Contains(body, "too large"):
		hint = "over a size limit of the server: MDDB_DICOM_MAX_UPLOAD_BYTES for one file or ZIP, MDDB_DICOM_MAX_SERIES_BYTES for one series; an unpacked directory is sent in smaller requests than a ZIP"
	case code == http.StatusBadRequest && strings.Contains(body, "subject"):
		hint = "name the subject with --subject, or set MDDB_DICOM_PSEUDONYM_KEY on the server"
	default:
		return err
	}
	return fmt.Errorf("%s: %w", hint, err)
}

// printDicomJSON writes the --json form of an import: how many files went
// out, how many were left, and the server's answer to each request.
func printDicomJSON(src *dicomSource, answers []json.RawMessage) {
	raw, _ := json.Marshal(map[string]any{ // counts and JSON that has been parsed: always encodes
		"files": len(src.files), "skippedNotDicom": src.notDicom, "skippedNotRegular": src.notRegular, "requests": answers,
	})
	fmt.Println(printableJSON(raw))
}

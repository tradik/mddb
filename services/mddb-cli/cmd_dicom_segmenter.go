package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// mddb-cli dicom segmenter: the segmentation model the operator connected to the
// server. The command line only asks the server; pixels go from there.

// dicomJobPause is the time between two questions about a job. A variable only so
// that a test need not wait.
var dicomJobPause = 2 * time.Second

func newDicomSegmenterCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "segmenter",
		Short: "Have the connected segmentation model outline structures",
		Long: `Use the segmentation model that the operator of the server connected with
MDDB_DICOM_SEGMENTER_URL. What it returns is stored as masks beside those the
server made, for a clinician to check.`,
	}
	cmd.AddCommand(newDicomSegmenterInfoCmd(), newDicomSegmenterRunCmd(),
		newDicomSegmenterJobCmd("status", "Show how far a job is", func(collection, id string) error {
			return dicomFetch(context.Background(), "/v1/dicom/segmenter/job", url.Values{"collection": {collection}, "id": {id}}, printDicomJob)
		}),
		newDicomSegmenterJobCmd("cancel", "End a job; masks it stored stay", func(collection, id string) error {
			return dicomAnswer("/v1/dicom/segmenter/cancel", map[string]any{"collection": collection, "id": id}, printDicomJob)
		}))
	return cmd
}

// dicomCollectionFlag adds the collection every one of these commands needs.
func dicomCollectionFlag(cmd *cobra.Command, collection *string) {
	cmd.Flags().StringVarP(collection, "collection", "c", "", "Collection of the series (required)")
	_ = cmd.MarkFlagRequired("collection")
}

func newDicomSegmenterInfoCmd() *cobra.Command {
	var collection string
	cmd := &cobra.Command{
		Use:          "info --collection <name>",
		Short:        "Show the model, its structures and the jobs of a collection",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(*cobra.Command, []string) error {
			return dicomFetch(context.Background(), "/v1/dicom/segmenter", url.Values{"collection": {collection}}, printDicomSegmenter)
		},
	}
	dicomCollectionFlag(cmd, &collection)
	return cmd
}

func newDicomSegmenterRunCmd() *cobra.Command {
	var collection string
	var recognizable, noWait bool
	cmd := &cobra.Command{
		Use:   "run <series key|study key> --collection <name>",
		Short: "Send a series, or each suitable series of a study, to the model",
		Long: `Send the HU values and the geometry of a series to the segmentation model and
store the structures it finds as masks. With the key of a study every CT series of
it is sent, one after the other.

The command waits for the end of the job; --no-wait prints the id and returns.
Stopping the command does not stop the job: use "dicom segmenter cancel".

A scan that shows the head can show who the person is. It is sent only with
--allow-recognizable.

  mddb-cli dicom segmenter run dicom/1.2.3/4.5.6 -c scans
  mddb-cli dicom segmenter run dicom/1.2.3 -c scans --no-wait`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			body := map[string]any{"collection": collection, "key": args[0]}
			if strings.Count(args[0], "/") < 2 {
				body = map[string]any{"collection": collection, "study": args[0]}
			}
			if recognizable {
				body["allowRecognizable"] = true
			}
			return runDicomSegmenter(collection, body, noWait)
		},
	}
	dicomCollectionFlag(cmd, &collection)
	cmd.Flags().BoolVar(&recognizable, "allow-recognizable", false, "Also send a series that shows a head or face")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "Do not wait for the end of the job")
	return cmd
}

// dicomJobStatus is what the command needs to know of a job.
type dicomJobStatus struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

func runDicomSegmenter(collection string, body map[string]any, noWait bool) error {
	raw, err := askImaging(context.Background(), http.MethodPost, "/v1/dicom/segmenter/run", body)
	if err != nil {
		return err
	}
	var job dicomJobStatus
	for {
		if err := json.Unmarshal(raw, &job); err != nil {
			return fmt.Errorf("the server's answer is not JSON: %w", err)
		}
		if noWait || job.State != "running" {
			break
		}
		time.Sleep(dicomJobPause)
		query := url.Values{"collection": {collection}, "id": {job.ID}}
		if raw, err = askImaging(context.Background(), http.MethodGet, "/v1/dicom/segmenter/job?"+query.Encode(), nil); err != nil {
			return fmt.Errorf("job %s: %w", printable(job.ID), err)
		}
	}
	err = dicomShow(raw, printDicomJob)
	if job.State == "failed" || job.State == "cancelled" {
		err = errors.New("the job was not finished: " + job.State)
	}
	return err
}

func newDicomSegmenterJobCmd(name, short string, run func(collection, id string) error) *cobra.Command {
	var collection string
	cmd := &cobra.Command{
		Use:          name + " <job id> --collection <name>",
		Short:        short,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE:         func(_ *cobra.Command, args []string) error { return run(collection, args[0]) },
	}
	dicomCollectionFlag(cmd, &collection)
	return cmd
}

func printDicomSegmenter(a map[string]any) {
	if problem := asString(a["problem"]); problem != "" {
		fmt.Println("problem: " + printable(problem))
	}
	if model := dicomModel(a["model"]); model != "" {
		ready := "ready"
		if a["ready"] != true {
			ready = "busy"
		}
		fmt.Println("model " + model + "\t" + ready)
	}
	for _, item := range asList(a["structures"]) {
		s := asMap(item)
		line := "  " + printable(asString(s["name"]))
		switch organ := asString(s["organ"]); {
		case s["stored"] == false:
			line += "\tnot stored"
		case organ != "":
			line += "\tstored as " + printable(organ)
		}
		fmt.Println(line)
	}
	for _, job := range asList(a["jobs"]) {
		printDicomJob(asMap(job))
	}
}

// dicomModel is the name of a model with its version, empty for none.
func dicomModel(model any) string {
	m := asMap(model)
	if asString(m["id"]) == "" {
		return ""
	}
	return printable(asString(m["id"])) + ", version " + printable(asString(m["version"]))
}

func printDicomJob(a map[string]any) {
	fmt.Println("job " + dicomColumns(asString(a["id"]), asString(a["state"]), asString(a["startedAt"])))
	for _, item := range asList(a["series"]) {
		s := asMap(item)
		line := "  " + dicomColumns(asString(s["key"]), asString(s["state"]))
		if share, ok := s["progress"].(float64); ok {
			line += fmt.Sprintf(" %.0f %%", 100*share)
		}
		if message := asString(s["message"]); message != "" {
			line += "\t" + printable(message)
		}
		if model := dicomModel(s["model"]); model != "" {
			line += "\tmodel " + model
		}
		fmt.Println(line)
		for _, mask := range asList(s["masks"]) {
			m := asMap(mask)
			fmt.Println("    " + dicomColumns(asString(m["key"]), asString(m["label"])) + "\t" + dicomVolume(m["volumeMm3"]))
		}
		for _, left := range asList(s["notStored"]) {
			n := asMap(left)
			fmt.Println("    not stored: " + dicomColumns(asString(n["name"]), asString(n["message"])))
		}
	}
}

// newDicomCurrentCmd chooses between the outlines of an organ.
func newDicomCurrentCmd() *cobra.Command {
	var collection string
	cmd := &cobra.Command{
		Use:   "current <mask key> --collection <name>",
		Short: "Choose the outline of an organ that reports use",
		Long: `Choose which mask of an organ counts when a series has one the server made and one
of a segmentation model. Reports and reviews use the chosen one; the others stay
stored. The answer lists all outlines of the organ.

  mddb-cli dicom current dicom/1.2.3/4.5.6/masks/liver -c scans`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			return dicomAnswer("/v1/dicom/mask/current", map[string]any{"collection": collection, "mask": args[0]}, func(a map[string]any) {
				for _, item := range asList(a["outlines"]) {
					o := asMap(item)
					line := dicomColumns(asString(o["maskKey"]), asString(o["source"]), asString(o["reviewStatus"]))
					if model := dicomModel(o["model"]); model != "" {
						line += "\tmodel " + model
					}
					if o["current"] == true {
						line += "\tcurrent"
					}
					fmt.Println(line)
				}
			})
		},
	}
	dicomCollectionFlag(cmd, &collection)
	return cmd
}

package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// mddb-cli dicom hypotheses: the explanations for a followed focus, weighed by
// the server from published rates, its measurements and the clinician's inputs.

func newDicomHypothesesCmd() *cobra.Command {
	var collection, subject, scenario string
	var centre []int
	var set []string
	var store, deidentify bool
	cmd := &cobra.Command{
		Use:   "hypotheses <mask key> --collection <name> --subject <id>",
		Short: "Compare the explanations for a dense focus that is followed",
		Long: `Compare the explanations for a dense focus seen after a treatment. Name the mask
of the organ and the place of the focus with --at, or the stored mask of the focus
alone. The treatment has to be entered first with "dicom events add".

Every input is published, measured or assumed. Assumed inputs have no default. The
command lists those that are missing, and --set gives them as fractions of 1, once
for each: a value, or a range from low to high. Without a value for every input,
the result is a range.

The result is a calculation for a clinician to assess. It is not a diagnosis.

  mddb-cli dicom hypotheses dicom/1.2.3/4.5.6/masks/left-kidney -c scans \
    --subject case-17 --at 40,210,310 --set <factor>=<value> --set <factor>=<low>..<high>`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			focus := map[string]any{"mask": args[0]}
			if cmd.Flags().Changed("at") {
				if len(centre) != 3 {
					return errors.New("--at needs SLICE,ROW,COLUMN")
				}
				focus["centre"] = map[string]int{"slice": centre[0], "row": centre[1], "column": centre[2]}
			}
			factors, err := dicomFactors(set)
			if err != nil {
				return err
			}
			body := map[string]any{"collection": collection, "subjectId": subject, "focus": focus, "text": true,
				"settings": map[string]any{"factors": factors}}
			if scenario != "" {
				body["scenario"] = scenario
			}
			if store {
				body["store"] = true
			}
			if deidentify {
				body["deidentify"] = true
			}
			ctx, cancel := context.WithTimeout(context.Background(), dicomReportWait)
			defer cancel()
			return dicomAnswerWithin(ctx, "/v1/dicom/hypotheses", body, printDicomHypotheses)
		},
	}
	dicomSubjectFlags(cmd, &collection, &subject)
	cmd.Flags().IntSliceVar(&centre, "at", nil, "A voxel near the focus as SLICE,ROW,COLUMN")
	cmd.Flags().StringVar(&scenario, "scenario", "", "Set of explanations (default: the first of the server)")
	cmd.Flags().StringArrayVar(&set, "set", nil, "Input as factor=value or factor=low..high, from 0 to 1; repeat for each")
	cmd.Flags().BoolVar(&store, "store", false, "Store the calculation with its inputs")
	cmd.Flags().BoolVar(&deidentify, "deidentify", false, "Leave out keys, the subject and dates")
	return cmd
}

// dicomFactors reads the --set flags. The server checks names and limits.
func dicomFactors(set []string) (map[string]any, error) {
	factors := map[string]any{}
	for _, item := range set {
		name, text, _ := strings.Cut(item, "=")
		low, high, isRange := strings.Cut(text, "..")
		estimate := map[string]any{}
		var wrong error
		if isRange {
			var lowest, highest float64
			var errHigh error
			lowest, wrong = strconv.ParseFloat(low, 64)
			highest, errHigh = strconv.ParseFloat(high, 64)
			wrong = errors.Join(wrong, errHigh)
			estimate["low"], estimate["high"] = lowest, highest
		} else {
			estimate["value"], wrong = strconv.ParseFloat(text, 64)
		}
		if name == "" || wrong != nil {
			return nil, fmt.Errorf("--set %s: write factor=value or factor=low..high", printable(item))
		}
		if _, twice := factors[name]; twice {
			return nil, fmt.Errorf("--set gives %s twice", printable(name))
		}
		factors[name] = estimate
	}
	return factors, nil
}

func printDicomHypotheses(a map[string]any) {
	for line := range strings.Lines(asString(a["text"])) {
		fmt.Println(printable(strings.TrimRight(line, "\n")))
	}
	for _, id := range asList(asMap(a["result"])["missing"]) {
		fmt.Println("missing: --set " + printable(asString(id)) + "=...")
	}
	if key := asString(asMap(a["stored"])["key"]); key != "" {
		fmt.Println("stored as", printable(key))
	}
}

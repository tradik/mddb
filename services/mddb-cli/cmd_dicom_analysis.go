package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

// mddb-cli dicom spine, aorta, body, wall, bowel, vessels, appendix and
// entheses, and their comparisons: the server measures a whole CT series, and what it measured is printed here as
// lines with tabs. The files cmd_dicom_*_print.go write them.

// dicomAnalysisWait is longer than the minute the server allows itself for a
// series; a comparison may measure two, and an analysis what it needs before it.
const dicomAnalysisWait = 75 * time.Second

// dicomAnalysis describes one of them.
type dicomAnalysis struct {
	name, short, long string
	// masks says what --store-masks stores; empty when there are none to store.
	masks         string
	show, compare func(map[string]any)
	// limits: the comparison has options of its own.
	limits bool
	// published: there are published values for its measurements.
	published bool
	// before is how many other analyses the server may have to make first.
	before int
}

// wait is the longest time for a number of series.
func (a dicomAnalysis) wait(series int) time.Duration {
	return time.Duration(series*(1+a.before)) * dicomAnalysisWait
}

var dicomAnalyses = []dicomAnalysis{
	{
		name: "spine", short: "Measure the vertebral column", masks: "every vertebral body", show: printDicomSpine, compare: printDicomSpineChanges, limits: true, published: true,
		long: `Measure every vertebral body and disc space in a CT series: heights, density,
the depth of the canal, and the levels that differ from the adjacent ones. The
slices may be at most 3 mm apart.`,
	},
	{
		name: "aorta", short: "Measure the aorta", masks: "the aorta and the calcium in its wall", show: printDicomAorta, compare: printDicomAortaChanges, limits: true, published: true,
		long: `Measure the aorta and the common iliac arteries in a CT series: the largest
diameters, the length, the calcium in the wall, and the places that are wider or
narrower than the vessel next to them. The parts of the aorta have certain names
once "dicom spine" was run on the same series.`,
	},
	{
		name: "body", short: "Measure the trunk, its fat and its muscles", masks: "the classes of tissue in the slice at the level", show: printDicomBody, compare: printDicomBodyChanges, published: true,
		long: `Measure the trunk in a CT series at the level of a vertebra: circumference, fat
under the skin and in the abdomen, area and density of the muscles, and volumes
over the scanned part of the abdomen. Run "dicom spine" on the same series first:
it gives the level, and a comparison needs it for both series.`,
	},
	{
		name: "wall", short: "Follow the abdominal wall", masks: "what lies beyond the wall at every place to review", show: printDicomWall, compare: printDicomWallChanges, before: 1,
		long: `Follow the muscles and fascia around the abdomen in a CT series: places where
contents of the abdomen may lie beyond them, the distance between the rectus
muscles, both groins and the opening of the diaphragm for the oesophagus. The
slices may be at most 5 mm apart. A scan at rest can miss a defect.`,
	},
	{
		name: "bowel", short: "Measure the bowel", masks: "gas, gas outside bowel, outpouchings and every part that was followed", show: printDicomBowel, compare: printDicomBowelChanges, before: 2,
		long: `Look at the bowel in a CT series: gas, fluid and dense content, calibres,
gas-fluid levels, gas outside bowel and outpouchings. Read first how much was
followed: collapsed bowel and loops with fluid only are not. Inflammation, polyps
and tumours are not assessed. The slices may be at most 5 mm apart.`,
	},
	{
		name: "vessels", short: "Follow the blood vessels", masks: "each system of vessels, the vena cava, the calcium and every place to review", show: printDicomVessels, compare: printDicomVesselsChanges, limits: true, before: 1,
		long: `Follow the branches of the aorta, the vena cava with its branches and the portal
system in a CT series: diameters, calcium, and places that are narrower or wider
than the vessel before and behind. Without contrast agent, or with slices more than
3 mm apart, no branches are followed, and the answer says why. Masks of the kidneys,
the liver and the spleen give branches their names. The branches were tried out on
drawn vessels only, not on scans of patients with contrast agent. A comparison needs
both series at the same phase of the contrast agent.`,
	},
	{
		name: "appendix", short: "Look for the appendix", show: printDicomAppendix, compare: printDicomAppendixChanges, before: 3,
		long: `Look for the appendix at the caecum in a CT series: its diameter, wall and content,
dense objects inside, and the fat and fluid around it. The answer begins with how
sure it is. Without contrast agent or with little fat around the caecum the tube may
be a vessel or a loop of bowel. The slices may be at most 3 mm apart.`,
	},
	{
		name: "entheses", short: "Look for calcium at the attachments of tendons", show: printDicomEntheses, compare: printDicomEnthesesChanges,
		long: `Look for calcium where tendons are attached to the pelvis and the upper thigh in a CT
series, and measure both iliopsoas muscles. CT does not show tears or inflammation
of tendons, so the answer says nothing about them. Run "dicom vessels" on the same
series first to tell calcium of the vessels apart. The slices may be at most 3 mm
apart.`,
	},
}

func newDicomAnalysisCmds() []*cobra.Command {
	var out []*cobra.Command
	for _, a := range dicomAnalyses {
		out = append(out, a.command(), a.compareCommand())
	}
	return out
}

// dicomOptions adds a value of a flag that holds JSON to a request.
func dicomOptions(body map[string]any, field, flag, value string) error {
	if value == "" {
		return nil
	}
	var options map[string]any
	if err := json.Unmarshal([]byte(value), &options); err != nil {
		return fmt.Errorf("--%s is not a JSON object: %w", flag, err)
	}
	body[field] = options
	return nil
}

func (a dicomAnalysis) command() *cobra.Command {
	var collection, options, references string
	var store bool
	cmd := &cobra.Command{
		Use:   a.name + " <series key> --collection <name>",
		Short: a.short + " in a CT series",
		Long: a.long + `

What is listed is for a clinician to assess. It is not a diagnosis, and an empty
list does not mean that nothing is there.

  mddb-cli dicom ` + a.name + ` dicom/1.2.3/4.5.6 -c scans`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			body := map[string]any{"collection": collection, "key": args[0]}
			if store {
				body["storeMasks"] = true
			}
			if err := dicomOptions(body, "options", "options", options); err != nil {
				return err
			}
			if wanted := dicomReferencesWanted(references); wanted != nil {
				body["references"] = wanted
			}
			ctx, cancel := context.WithTimeout(context.Background(), a.wait(1))
			defer cancel()
			return dicomAnswerWithin(ctx, "/v1/dicom/"+a.name, body, func(answer map[string]any) {
				a.show(answer)
				printDicomReferences(answer["references"])
			})
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the series (required)")
	cmd.Flags().StringVar(&options, "options", "", "Options of the API as a JSON object")
	if a.published {
		cmd.Flags().StringVar(&references, "references", "all", dicomReferencesHelp)
	}
	if a.masks != "" {
		cmd.Flags().BoolVar(&store, "store-masks", false, "Store "+a.masks+" as masks of the series")
	}
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

func (a dicomAnalysis) compareCommand() *cobra.Command {
	var collection, options, limits string
	cmd := &cobra.Command{
		Use:   a.name + "-compare <earlier series key> <later series key> --collection <name>",
		Short: a.short + " at two dates and list what changed",
		Long: a.long + `

This command measures two series of one subject, the earlier one first, and lists
what changed. It is not a diagnosis.

  mddb-cli dicom ` + a.name + `-compare dicom/1.2.3/4.5.6 dicom/1.2.7/4.5.8 -c scans`,
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			body := map[string]any{"collection": collection, "beforeKey": args[0], "afterKey": args[1]}
			if err := dicomOptions(body, "options", "options", options); err != nil {
				return err
			}
			if err := dicomOptions(body, "compareOptions", "compare-options", limits); err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), a.wait(2))
			defer cancel()
			return dicomAnswerWithin(ctx, "/v1/dicom/"+a.name+"/compare", body, func(answer map[string]any) {
				fmt.Printf("from %s to %s\n", dicomDate(answer["beforeDate"]), dicomDate(answer["afterDate"]))
				a.compare(answer)
			})
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the series (required)")
	cmd.Flags().StringVar(&options, "options", "", "Options of the API for measuring, as a JSON object")
	if a.limits {
		cmd.Flags().StringVar(&limits, "compare-options", "", "From which change on something is listed, as a JSON object")
	}
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

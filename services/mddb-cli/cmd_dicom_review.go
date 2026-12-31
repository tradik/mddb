package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	mddb "github.com/tradik/mddb/clients/go/mddb/v2"
)

// mddb-cli dicom segment and dicom review: the server finds an organ in a CT
// series, stores it as a mask, and lists places in it for a person to look at.

// dicomMasksPart separates the key of a series from the name of its mask.
const dicomMasksPart = "/masks/"

func newDicomSegmentCmd() *cobra.Command {
	var collection, organ, focus, name, prefer string
	var centre []int
	cmd := &cobra.Command{
		Use:   "segment <series key> --collection <name> --organ <organ>",
		Short: "Find an organ in a CT series and store it as a mask",
		Long: `Ask the server to find an organ in an abdominal CT series and to store it as a
mask. The organs are ` + dicomOrganNames + `.
The server refuses when it cannot find the organ, or is not sure of it.
"dicom organs" looks for all of them at once.

--prefer segmenter takes the outline that a connected segmentation model made of
the organ ("dicom segmenter run"). Without one the server finds the organ and
says why.

With --focus and --at it stores one of the dense foci that "dicom review" lists
as a mask of its own.

  mddb-cli dicom segment dicom/1.2.3/4.5.6 -c scans --organ leftKidney
  mddb-cli dicom segment dicom/1.2.3/4.5.6 -c scans \
    --focus dicom/1.2.3/4.5.6/masks/left-kidney --at 40,210,310`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			body := map[string]any{"collection": collection, "key": args[0]}
			if name != "" {
				body["name"] = name
			}
			switch {
			case (organ == "") == (focus == ""):
				return errors.New("give either --organ or --focus")
			case organ != "":
				body["organ"] = organ
				if prefer != "" {
					body["prefer"] = prefer
				}
			case len(centre) != 3:
				return errors.New("--focus needs --at SLICE,ROW,COLUMN")
			default:
				body["focus"] = map[string]any{"mask": focus, "centre": map[string]int{"slice": centre[0], "row": centre[1], "column": centre[2]}}
			}
			return dicomAnswer("/v1/dicom/segment", body, printDicomMask)
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the series (required)")
	cmd.Flags().StringVar(&organ, "organ", "", "Organ to find, such as liver or leftKidney")
	cmd.Flags().StringVar(&prefer, "prefer", "", "With --organ: builtin (the default) or segmenter")
	cmd.Flags().StringVar(&focus, "focus", "", "Mask key of the organ whose dense focus is stored")
	cmd.Flags().IntSliceVar(&centre, "at", nil, "Centre of the focus as SLICE,ROW,COLUMN")
	cmd.Flags().StringVar(&name, "name", "", "Name of the mask in its key (default: made from the label)")
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

func newDicomReviewCmd() *cobra.Command {
	var collection, reference, references, stones string
	var novelty bool
	cmd := &cobra.Command{
		Use:   "review <mask key> --collection <name>",
		Short: "List places in a mask for a person to look at",
		Long: `Ask the server for the places in an organ mask that a person should look at:
parts of another density, dense foci in a kidney, the gallbladder, the urinary
bladder or the pancreas, and what changed between the dates that have a mask with
the same label. --novelty also
lists regions that are unlike the rest of the organ or unlike earlier dates.

A dense focus of a kidney is also measured as a possible stone: size, density,
distance to the skin, and the rates of success that published studies saw for
stones like it. The volume of an organ stands beside published values.

The list is not a diagnosis.

  mddb-cli dicom review dicom/1.2.3/4.5.6/masks/left-kidney -c scans`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			series, _, ok := strings.Cut(args[0], dicomMasksPart)
			if !ok {
				return fmt.Errorf("%s is not the key of a mask", printable(args[0]))
			}
			body := map[string]any{"collection": collection, "key": series, "mask": args[0]}
			if reference != "" {
				body["reference"] = reference
			}
			if novelty {
				body["novelty"] = map[string]any{}
			}
			if wanted := dicomReferencesWanted(references); wanted != nil {
				body["references"] = wanted
			}
			if err := dicomOptions(body, "stoneFacts", "stone-options", stones); err != nil {
				return err
			}
			return dicomAnswer("/v1/dicom/review", body, printDicomReview)
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the mask (required)")
	cmd.Flags().StringVar(&reference, "reference", "", "Mask key of another date; places are then also given in its frame")
	cmd.Flags().StringVar(&references, "references", "all", dicomReferencesHelp)
	cmd.Flags().StringVar(&stones, "stone-options", "", "Marks and published models for dense foci of a kidney, as a JSON object")
	cmd.Flags().BoolVar(&novelty, "novelty", false, "Also compare small cubes of the organ by vectors")
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

// askImaging sends a request to the imaging module. Its error is safe to print.
func askImaging(ctx context.Context, method, path string, body any) ([]byte, error) {
	raw, err := newClient().Do(ctx, method, path, body)
	if err != nil {
		return nil, imagingError(err)
	}
	return raw, nil
}

// imagingError explains a refusal of the imaging module, and prints safely.
func imagingError(err error) error {
	// 404 is also the answer for a study, a series or a mask that is not there,
	// and what is said about 400 and 413 is about an import.
	var refused *mddb.APIError
	if !errors.As(err, &refused) || !slices.Contains([]int{http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge}, refused.StatusCode) {
		err = explainDicomError(err)
	}
	return printableError{err}
}

// dicomAnswer sends a request to the imaging module and prints the answer.
func dicomAnswer(path string, body map[string]any, show func(map[string]any)) error {
	return dicomAnswerWithin(context.Background(), path, body, show)
}

// dicomAnswerWithin does it for work that may take longer than the time a client
// waits by itself: the deadline of ctx holds in place of it.
func dicomAnswerWithin(ctx context.Context, path string, body map[string]any, show func(map[string]any)) error {
	raw, err := askImaging(ctx, http.MethodPost, path, body)
	if err != nil {
		return err
	}
	return dicomShow(raw, show)
}

func printDicomMask(a map[string]any) {
	fmt.Printf("%s\t%s\t%s\n", printable(asString(a["key"])), printable(asString(a["label"])), dicomVolume(a["volumeMm3"]))
	if why := asString(asMap(a["fallback"])["message"]); why != "" {
		fmt.Println("found by the server: " + printable(why))
	}
}

func printDicomReview(a map[string]any) {
	for _, item := range asList(a["dates"]) {
		d := asMap(item)
		volume := "volume unknown"
		if ml, ok := d["volumeMl"].(float64); ok {
			volume = dicomVolume(1000 * ml)
		}
		fmt.Printf("date %s\t%s\tmean %s HU\n", printable(asString(d["studyDate"])), volume, dicomNumber(d["meanHu"]))
	}
	for _, item := range asList(a["candidates"]) {
		c := asMap(item)
		fmt.Printf("density %s\tat %s\t%s\tdifference %s HU\n",
			printable(asString(c["direction"])), dicomPlace(c), dicomVolume(1000*asFloat(c["volumeMl"])), dicomNumber(c["differenceHu"]))
	}
	for _, item := range asList(a["denseFoci"]) {
		f := asMap(item)
		fmt.Printf("dense focus\tat %s\t%s mm\tmaximum %s HU\tsuggestion %s, confidence %s\n",
			dicomPlace(f), dicomNumber(f["maxDiameterMm"]), dicomNumber(f["maxHu"]), printable(asString(f["suggestion"])), dicomNumber(f["confidence"]))
		printDicomStone(f)
	}
	printDicomLiver(asMap(a["liverDensity"]))
	printDicomPancreas(asMap(a["pancreasDensity"]))
	printDicomReferences(a["references"])
	for _, item := range asList(asMap(a["novelty"])["regions"]) {
		r := asMap(item)
		var sets []string
		for _, set := range asList(r["flaggedBy"]) {
			sets = append(sets, printable(asString(set)))
		}
		fmt.Printf("unusual region\tat %s\t%s\tscore %s\tunlike %s\n",
			dicomPlace(r), dicomVolume(1000*asFloat(r["volumeMl"])), dicomNumber(r["score"]), strings.Join(sets, ", "))
	}
}

// printDicomLiver shows the density of a liver, nothing for another organ.
func printDicomLiver(l map[string]any) {
	if len(l) == 0 {
		return
	}
	line := "liver tissue\tmean " + dicomNumber(l["meanHu"]) + " HU"
	if d, ok := l["liverMinusSpleenHu"]; ok {
		line += "\tliver minus spleen " + dicomNumber(d) + " HU"
	}
	fmt.Println(line)
	if reason := asString(l["contrastReason"]); reason != "" {
		fmt.Println("liver density not judged:", printable(reason))
	}
	for _, item := range asList(l["suggestions"]) {
		s := asMap(item)
		where := "the whole liver"
		if part := asString(s["part"]); part != "" {
			where = part
		}
		fmt.Printf("suggestion %s\t%s\n", printable(asString(s["suggestion"])), printable(where))
		for _, reason := range asList(s["reasons"]) {
			fmt.Println("  reason:", printable(asString(reason)))
		}
	}
}

// dicomPlace is the centre of a listed place, in the form --at takes.
func dicomPlace(m map[string]any) string {
	c := asMap(m["centre"])
	return fmt.Sprintf("%s,%s,%s", dicomNumber(c["slice"]), dicomNumber(c["row"]), dicomNumber(c["column"]))
}

// dicomVolume shows a volume in ml, and one below 1 ml in mm³.
func dicomVolume(mm3 any) string {
	v, ok := mm3.(float64)
	switch {
	case !ok:
		return "volume unknown"
	case v < 1000:
		return fmt.Sprintf("%.0f mm³", v)
	}
	return fmt.Sprintf("%.1f ml", v/1000)
}

func dicomNumber(v any) string { return strconv.FormatFloat(asFloat(v), 'g', -1, 64) }

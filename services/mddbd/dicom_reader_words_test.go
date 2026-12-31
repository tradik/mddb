package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/stats"
)

// readerPackages hold the warnings, limits, reasons and refusals that a review, an
// analysis and a report print as they are.
var readerPackages = []string{
	"aorta", "appendix", "bodycomp", "bodycomp/trunk", "bowel", "entheses", "hypotheses", "locate", "novelty", "reference", "review", "spine", "stonefacts", "vessels", "wall",
}

// readerFiles are the files of the server with such texts. The others name fields in
// the answers to a wrong request, where the caller needs them.
var readerFiles = regexp.MustCompile(`^dicom_(report|patient_history|wall|stonefacts|reference|bowel)`)

var inBrackets = regexp.MustCompile(`\[[^\]]*\]`)

// fieldNames are the names of fields in the sentences of a file. An error about the
// request or about a table of the operator may have them.
func fieldNames(t *testing.T, path string) (out []string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ImportSpec, *ast.Field:
			return false
		case *ast.CallExpr:
			called := ""
			switch f := n.Fun.(type) {
			case *ast.SelectorExpr:
				called = f.Sel.Name
			case *ast.Ident:
				called = f.Name
			}
			return called != "Errorf" && called != "New" && called != "dicomInvalid"
		case *ast.BasicLit:
			if n.Kind != token.STRING {
				return true
			}
			text, _ := strconv.Unquote(n.Value)
			if !strings.Contains(strings.TrimSpace(text), " ") {
				return true // a value or a key
			}
			for _, name := range camelCase.FindAllString(inBrackets.ReplaceAllString(text, ""), -1) {
				if name == "kV" {
					continue // the unit of the tube voltage
				}
				out = append(out, name+" in "+strconv.Quote(text))
			}
		}
		return true
	})
	return out
}

// A clinician reads these texts, and a field of the JSON form means nothing to them.
func TestReaderTextsHaveNoFieldNames(t *testing.T) {
	files, _ := filepath.Glob("dicom_*.go")
	var paths []string
	for _, path := range files {
		if readerFiles.MatchString(path) {
			paths = append(paths, path)
		}
	}
	for _, dir := range readerPackages {
		in, _ := filepath.Glob(filepath.Join("internal", dir, "*.go"))
		if len(in) == 0 {
			t.Errorf("no files in %s", dir)
		}
		paths = append(paths, in...)
	}
	for _, path := range paths {
		// The files check*.go read a table of the operator.
		if strings.HasSuffix(path, "_test.go") || strings.HasPrefix(filepath.Base(path), "check") {
			continue
		}
		for _, name := range fieldNames(t, path) {
			t.Errorf("%s: %s", path, name)
		}
	}
}

// The review and the measurements as a stone state one volume and one largest diameter
// of a focus, with one error.
func TestDicomStoneHasTheSizeOfTheReview(t *testing.T) {
	_, _, a := expServer(t)
	compared := 0
	for i := range a.DenseFoci {
		d := &a.DenseFoci[i]
		if d.StoneFacts == nil {
			continue
		}
		compared++
		size := d.StoneFacts.Size
		for _, c := range []struct {
			name  string
			value float64
			by    *stats.Uncertainty
			stone measured.Value
		}{{"volume", d.VolumeMm3, d.Uncertainty.VolumeMm3, size.VolumeMm3}, {"largest diameter", d.MaxDiameterMm, d.Uncertainty.MaxDiameterMm, size.LargestDiameterMm}} {
			by := c.by.PlusMinus
			if c.stone.Value != c.value || math.Abs(c.stone.Uncertainty.High-c.value-by) > 1e-9 || math.Abs(c.stone.Uncertainty.Low-max(0, c.value-by)) > 1e-9 {
				t.Errorf("%s: the review has %v +/- %v, the stone %+v", c.name, c.value, by, c.stone)
			}
		}
	}
	if compared == 0 {
		t.Error("no focus was measured")
	}
}

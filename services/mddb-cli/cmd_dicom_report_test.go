package main

import (
	"fmt"
	"math"
	"testing"
)

// R-09: the server chooses the entry number, so whatever it is, it names a
// local file only when it is the number of one in the batch.
func TestDicomReportEntryNames(t *testing.T) {
	batch := []dicomFile{{name: "first.dcm"}, {name: "second.dcm"}}
	r := newDicomReport(&dicomSource{})
	for entry, want := range map[float64]string{
		1: "first.dcm", 2: "second.dcm",
		0: "entry 0", 0.5: "entry 0.5", 1.5: "entry 1.5", 2.5: "entry 2.5", 3: "entry 3", -1: "entry -1",
		1e300: "entry 1e+300", -1e300: "entry -1e+300", math.MaxInt64: "entry 9.223372036854776e+18",
		math.Inf(1): "entry +Inf", math.Inf(-1): "entry -Inf",
	} {
		if got := r.entryName(entry, batch); got != want {
			t.Errorf("%v: %q, want %q", entry, got, want)
		}
	}
	if got := r.entryName(math.NaN(), batch); got != "entry NaN" {
		t.Errorf("not a number: %q", got)
	}
	if got := r.entryName(1, nil); got != "entry 1" {
		t.Errorf("an empty batch: %q", got)
	}
	if got := newDicomReport(&dicomSource{ext: ".zip"}).entryName(1, batch); got != "entry 1" {
		t.Errorf("a ZIP: %q", got)
	}
}

// The same through an answer: none of these may end the import.
func TestDicomReportHostileEntries(t *testing.T) {
	r := newDicomReport(&dicomSource{})
	entries := []string{"0", "0.5", "-3", "1e300", "9223372036854775808", `"NaN"`, "null", "{}"}
	for _, entry := range entries {
		if err := r.add(fmt.Appendf(nil, `{"problems":[{"entry":%s,"message":"m"}]}`, entry), []dicomFile{{name: "a.dcm"}}); err != nil {
			t.Errorf("%s: %v", entry, err)
		}
	}
	if r.problems != len(entries) {
		t.Errorf("%d problems", r.problems)
	}
}

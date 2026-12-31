package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

// Synthetic studies of one subject. Every CT is a block of 40 HU in air with
// two bodies in it: a cuboid of 500 HU, and a number of voxels of 150 HU that
// a test can change between dates.

const (
	e2eSlices = 16
	e2eSide   = 32 // rows and columns
	// The spacings of impSlice's elements, in mm.
	e2eRowMm, e2eColMm, e2eSliceMm = 0.7, 0.8, 1.25
	e2eVoxelMm3                    = e2eRowMm * e2eColMm * e2eSliceMm
	// e2eUsual and e2ePlanted are the voxels of 150 HU at an ordinary date
	// and at the one with the change.
	e2eUsual, e2ePlanted = 64, 192
	e2eCuboidVoxels      = 4 * 8 * 8
)

// e2eStudy is one CT study with one series.
type e2eStudy struct {
	number int
	date   string // YYYY-MM-DD
	voxels int    // of 150 HU
}

// e2eHistory are the comparable CT studies; the third holds the change.
var e2eHistory = []e2eStudy{
	{1, "2025-01-10", e2eUsual}, {2, "2025-02-10", e2eUsual}, {3, "2025-03-10", e2ePlanted},
	{4, "2025-04-10", e2eUsual}, {5, "2025-05-10", e2eUsual},
}

func (c e2eStudy) studyUID() string { return fmt.Sprintf("2.25.71%02d", c.number) }
func (c e2eStudy) studyKey() string { return dicomStudyKey(c.studyUID()) }
func (c e2eStudy) key() string {
	return dicomSeriesKey(c.studyUID(), fmt.Sprintf("2.25.72%02d", c.number))
}

// e2eWithin reports first <= v < end.
func e2eWithin(v, first, end int) bool { return v >= first && v < end }

// hu is the value of one voxel, counted from 0.
func (c e2eStudy) hu(slice, row, col int) int {
	if e2eWithin(slice, 6, 10) && e2eWithin(row, 12, 20) && e2eWithin(col, 10, 18) {
		return 500
	}
	// 8 slices of 6×8 voxels, filled in reading order.
	if e2eWithin(slice, 4, 12) && e2eWithin(row, 21, 27) && e2eWithin(col, 19, 27) &&
		(slice-4)*48+(row-21)*8+col-19 < c.voxels {
		return 150
	}
	if e2eWithin(slice, 2, 14) && e2eWithin(row, 4, 28) && e2eWithin(col, 4, 28) {
		return 40
	}
	return -1000
}

// values are the voxels in stored order.
func (c e2eStudy) values() []float64 {
	var out []float64
	for slice := range e2eSlices {
		for row := range e2eSide {
			for col := range e2eSide {
				out = append(out, float64(c.hu(slice, row, col)))
			}
		}
	}
	return out
}

// identity are the elements that place a file in the study.
func (c e2eStudy) identity(n int) []dicomElement {
	return []dicomElement{
		{0x0008, 0x0018, "UI", fmt.Sprintf("2.25.73%02d%04d", c.number, n)},
		{0x0008, 0x0020, "DA", strings.ReplaceAll(c.date, "-", "")},
		{0x0020, 0x000D, "UI", c.studyUID()},
		{0x0020, 0x000E, "UI", fmt.Sprintf("2.25.72%02d", c.number)},
		{0x0020, 0x0052, "UI", fmt.Sprintf("2.25.74%02d", c.number)},
		{0x0028, 0x0010, "US", uint16Value(e2eSide)},
		{0x0028, 0x0011, "US", uint16Value(e2eSide)},
	}
}

// file is one slice, counted from 0.
func (c e2eStudy) file(slice int, changes ...dicomElement) []byte {
	pixels := make([]byte, 0, 2*e2eSide*e2eSide)
	for row := range e2eSide {
		for col := range e2eSide {
			pixels = binary.LittleEndian.AppendUint16(pixels, uint16(c.hu(slice, row, col)+1024)) // #nosec G115 -- from 24 to 1524
		}
	}
	elements := impWith(impSlice(slice+1, c.identity(slice+1)...), dicomElement{0x7FE0, 0x0010, "OW", string(pixels)})
	return testDicomFile(impWith(elements, changes...)...)
}

// files are the slices from first up to end, in the wrong order.
func (c e2eStudy) files(first, end int, changes ...dicomElement) [][]byte {
	var out [][]byte
	for slice := end - 1; slice >= first; slice-- {
		out = append(out, c.file(slice, changes...))
	}
	return out
}

// zip is the study as one ZIP, with a file that is not DICOM.
func (c e2eStudy) zip(t *testing.T) []byte {
	t.Helper()
	entries := []impEntry{{"LEAKNAME/README.TXT", []byte("viewer")}}
	for i, f := range c.files(0, e2eSlices) {
		entries = append(entries, impEntry{fmt.Sprintf("LEAKNAME/IM%d", i), f})
	}
	return impZip(t, entries...)
}

// radiograph is an X-ray study of one image, marked as holding text.
func (c e2eStudy) radiograph() []byte {
	remove := func(group, element uint16) dicomElement { return dicomElement{group, element, "", ""} }
	return c.file(8,
		dicomElement{0x0008, 0x0060, "CS", "DX"}, dicomElement{0x0028, 0x0301, "CS", "YES"},
		dicomElement{0x0018, 0x1164, "DS", `0.15\0.15`},
		remove(0x0018, 0x0050), remove(0x0018, 0x1210), remove(0x0020, 0x0032), remove(0x0020, 0x0037),
		remove(0x0020, 0x0052), remove(0x0028, 0x0030), remove(0x0028, 0x1052), remove(0x0028, 0x1053))
}

// lossless is one slice in JPEG-LS, which the server does not decode.
func (c e2eStudy) lossless(slice int) []byte {
	const undefinedLength = "\xE0\x7F\x10\x00OB\x00\x00\xFF\xFF\xFF\xFF"
	file := c.file(slice, dicomElement{0x7FE0, 0x0010, "OW", ""})
	syntax := func(uid string) []byte { return dicomElement{0x0002, 0x0010, "UI", uid}.appendTo(nil, true) }
	file = bytes.Replace(file, syntax("1.2.840.10008.1.2.1\x00"), syntax("1.2.840.10008.1.2.4.80"), 1)
	file = append(file, undefinedLength...)
	file = append(file, "\xFE\xFF\x00\xE0\x00\x00\x00\x00"+"\xFE\xFF\x00\xE0\x04\x00\x00\x00\xFF\xD8\xFF\xD9"...)
	return append(file, "\xFE\xFF\xDD\xE0\x00\x00\x00\x00"...)
}

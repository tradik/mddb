package dicom

import (
	"encoding/binary"
	"strconv"
	"strings"
)

// words encodes 16-bit pixels.
func words(enc encoding, values ...int) []byte {
	var b []byte
	for _, v := range values {
		b = append16(b, enc, v)
	}
	return b
}

// picture describes the pixels of a fixture.
type picture struct {
	rows, columns     int
	allocated, stored int
	signed            bool
	photometric       string
}

func u16(v int) uint16 {
	return binary.LittleEndian.Uint16([]byte{byte(v & 0xFF), byte(v >> 8 & 0xFF)})
}

// identified is a data set with every identifying attribute filled in.
func identified(modality string) dataset {
	return dataset{}.
		with(0x00080016, "UI", "1.2.840.10008.5.1.4.1.1.2").
		with(0x00080018, "UI", "2.25.1001").
		with(0x00080020, "DA", "20260131").
		with(0x00080030, "TM", "101530.25").
		with(0x00080050, "SH", phantomAccession).
		with(0x00080060, "CS", modality).
		with(0x00080080, "LO", phantomSite).
		with(0x00080090, "PN", phantomReferrer).
		with(0x00100010, "PN", phantomName).
		with(0x00100020, "LO", phantomID).
		with(0x00100021, "LO", phantomSite).
		with(0x00100030, "DA", "19700101").
		with(0x00100040, "CS", "O").
		with(0x00101010, "AS", "056Y").
		with(0x0020000D, "UI", "2.25.1").
		with(0x0020000E, "UI", "2.25.2").
		with(0x00200013, "IS", "7")
}

// ctSlice is a CT data set: 4 rows of 3 signed 16-bit pixels, slope 2, intercept
// -1000, stored values -2, -1, 0 and so on.
func ctSlice(enc encoding) dataset {
	values := make([]int, 12)
	for i := range values {
		values[i] = i - 2
	}
	d := identified("CT").
		with(0x00180050, "DS", "2.5").
		with(0x00200032, "DS", `-10\-20\30`).
		with(0x00200037, "DS", `1\0\0\0\1\0`).
		with(0x00200052, "UI", "2.25.3").
		with(0x00280030, "DS", `0.5\0.25`).
		with(0x00281052, "DS", "-1000").
		with(0x00281053, "DS", "2")
	return picture{rows: 4, columns: 3, allocated: 16, stored: 16, signed: true, photometric: "MONOCHROME2"}.
		fields(d, words(enc, values...))
}

func ds(values ...float64) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.FormatFloat(v, 'g', 10, 64)
	}
	return strings.Join(parts, `\`)
}

package volume

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// BandHeaderBytes is the size of the header in front of the compressed values.
//
// Layout, all numbers little-endian:
//
//	0   4  magic "MVOL"
//	4   1  format version
//	5   1  codec
//	6   2  reserved, zero
//	8   4  columns
//	12  4  rows
//	16  4  CRC-32C of the raw values as 16-bit little-endian
//	20  …  one zstd frame
//
// The frame holds one number per value, in row order: the difference from the
// value one row above modulo 65536 (the first row as is), zigzag-mapped as a
// signed 16-bit number (0, -1, 1, -2 become 0, 1, 2, 3). The low bytes of all
// numbers come first, then all high bytes.
const BandHeaderBytes = 20

const (
	bandMagic   = "MVOL"
	bandVersion = 1

	// codecDeltaZstd is row delta, zigzag and byte planes, then zstd.
	codecDeltaZstd = 1
)

var (
	// ErrCorruptBand reports a chunk that is damaged or is not a chunk.
	ErrCorruptBand = errors.New("volume: corrupt band")
	// ErrBandMismatch reports an intact header that describes a band of
	// another size than the caller expects.
	ErrBandMismatch = errors.New("volume: band has another size")
	// ErrUnsupportedVersion reports a chunk or a manifest written in a format
	// this version cannot read.
	ErrUnsupportedVersion = errors.New("volume: unsupported format version")
)

func appendHeader(dst []byte, cols, rows int, checksum uint32) []byte {
	dst = append(dst, bandMagic...)
	dst = append(dst, bandVersion, codecDeltaZstd, 0, 0)
	dst = binary.LittleEndian.AppendUint32(dst, uint32(cols)) // #nosec G115 -- checked against MaxDimension by bandBytes
	dst = binary.LittleEndian.AppendUint32(dst, uint32(rows)) // #nosec G115 -- checked against MaxDimension by bandBytes
	return binary.LittleEndian.AppendUint32(dst, checksum)
}

// parseHeader checks the header against the size the caller expects and
// returns the checksum and the compressed values.
func parseHeader(data []byte, cols, rows int) (checksum uint32, payload []byte, err error) {
	if len(data) < BandHeaderBytes {
		return 0, nil, fmt.Errorf("%w: %d bytes is shorter than the header", ErrCorruptBand, len(data))
	}
	if string(data[:4]) != bandMagic {
		return 0, nil, fmt.Errorf("%w: wrong magic", ErrCorruptBand)
	}
	if data[4] != bandVersion || data[5] != codecDeltaZstd {
		return 0, nil, fmt.Errorf("%w: band version %d, codec %d", ErrUnsupportedVersion, data[4], data[5])
	}
	if data[6] != 0 || data[7] != 0 {
		return 0, nil, fmt.Errorf("%w: reserved bytes are set", ErrCorruptBand)
	}
	gotCols, gotRows := binary.LittleEndian.Uint32(data[8:]), binary.LittleEndian.Uint32(data[12:])
	if int64(gotCols) != int64(cols) || int64(gotRows) != int64(rows) {
		return 0, nil, fmt.Errorf("%w: %d rows × %d columns, expected %d × %d",
			ErrBandMismatch, gotRows, gotCols, rows, cols)
	}
	return binary.LittleEndian.Uint32(data[16:]), data[BandHeaderBytes:], nil
}

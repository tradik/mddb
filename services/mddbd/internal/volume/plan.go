// Package volume is the storage form of medical image pixels: how a slice is
// cut into bands, how a band is encoded, and the manifest that describes a
// series. It knows nothing about the database; keys here are suffixes that
// the store appends to its own collection and document prefix.
package volume

import (
	"errors"
	"fmt"
)

const (
	// MaxBandBytes is the largest raw size of one band. It keeps a stored
	// value, and the memory needed to read one, small and predictable.
	MaxBandBytes = 1 << 20
	// MaxDimension is the largest number of rows or columns of a slice. The
	// source format holds both as unsigned 16-bit numbers.
	MaxDimension = 1<<16 - 1

	bytesPerValue = 2
)

// The band number has a fixed width in keys, so the largest slice must not
// need more bands than that width can hold. A slice of MaxDimension in both
// directions has 8 rows per band and therefore 8192 bands.
const maxBands = 10_000

// ErrInvalidSize reports dimensions or values that cannot form a slice or a
// band.
var ErrInvalidSize = errors.New("volume: invalid size")

// Plan cuts a slice of rows×cols 16-bit values into bands of whole rows of at
// most MaxBandBytes each. Every band has bandRows rows except the last, which
// may be shorter (see RowsOfBand).
func Plan(rows, cols int) (bandRows, bands int, err error) {
	if err := checkDimensions(rows, cols); err != nil {
		return 0, 0, err
	}
	// MaxDimension columns take less than MaxBandBytes, so a row always fits.
	bandRows = min(rows, MaxBandBytes/(cols*bytesPerValue))
	return bandRows, countBands(rows, bandRows), nil
}

// RowsOfBand returns the number of rows in one band of a slice: bandRows, less
// for a short last band, and 0 for a band the slice does not have.
func RowsOfBand(rows, bandRows, band int) int {
	if rows <= 0 || bandRows <= 0 || band < 0 || band >= countBands(rows, bandRows) {
		return 0
	}
	return min(bandRows, rows-band*bandRows)
}

func countBands(rows, bandRows int) int {
	return (rows-1)/bandRows + 1
}

func checkDimensions(rows, cols int) error {
	if rows < 1 || rows > MaxDimension || cols < 1 || cols > MaxDimension {
		return fmt.Errorf("%w: %d rows × %d columns, each must be 1 to %d",
			ErrInvalidSize, rows, cols, MaxDimension)
	}
	return nil
}

// bandBytes returns the raw size of a band and refuses one that is over the
// limit. The division keeps the check free of overflow.
func bandBytes(cols, rows int) (int, error) {
	if err := checkDimensions(rows, cols); err != nil {
		return 0, err
	}
	if rows > MaxBandBytes/(cols*bytesPerValue) {
		return 0, fmt.Errorf("%w: a band of %d rows × %d columns is over %d bytes",
			ErrInvalidSize, rows, cols, MaxBandBytes)
	}
	return cols * rows * bytesPerValue, nil
}

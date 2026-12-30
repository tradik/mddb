package volume

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	// ManifestKey is the key suffix of the manifest of a series.
	ManifestKey = "m"
	// ChunkKeyPrefix starts the key suffix of every chunk of a series.
	ChunkKeyPrefix = "p|"

	sopHashLength = 16
	bandDigits    = 4 // holds every band number below maxBands
	digestLength  = 2 * sha256.Size
)

// ErrInvalidKey reports a slice hash, band number or key suffix that has the
// wrong form.
var ErrInvalidKey = errors.New("volume: invalid key")

// SopHash names one frame of one image: the first 16 hex characters of a
// SHA-256 over the UID and the frame number. The length in front of the UID
// keeps two different pairs from producing the same input.
func SopHash(sopInstanceUid string, frame int) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d:%s:%d", len(sopInstanceUid), sopInstanceUid, frame))
	return hex.EncodeToString(sum[:sopHashLength/2])
}

// SliceDigest returns the SHA-256, in hex, of a whole slice as 16-bit
// little-endian values.
func SliceDigest(values []uint16) string {
	hash := sha256.New()
	var buffer [4096]byte
	for len(values) > 0 {
		part := values[:min(len(values), len(buffer)/bytesPerValue)]
		for i, value := range part {
			binary.LittleEndian.PutUint16(buffer[i*bytesPerValue:], value)
		}
		hash.Write(buffer[:len(part)*bytesPerValue])
		values = values[len(part):]
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// ChunkKey returns the key suffix of one band of a slice. The band number has
// a fixed width, so the bands of a slice sort in order.
func ChunkKey(sopHash string, band int) (string, error) {
	if !isLowerHex(sopHash, sopHashLength) || band < 0 || band >= maxBands {
		return "", fmt.Errorf("%w: chunk of band %d", ErrInvalidKey, band)
	}
	return fmt.Sprintf("%s%0*d", SliceKeyPrefix(sopHash), bandDigits, band), nil
}

// SliceKeyPrefix returns the start of the key suffix of every chunk of a slice.
func SliceKeyPrefix(sopHash string) string {
	return ChunkKeyPrefix + sopHash + "|"
}

// ParseChunkKey is the inverse of ChunkKey. It accepts only what ChunkKey
// produces.
func ParseChunkKey(suffix string) (sopHash string, band int, err error) {
	rest, isChunk := strings.CutPrefix(suffix, ChunkKeyPrefix)
	sopHash, number, _ := strings.Cut(rest, "|")
	if !isChunk || !isLowerHex(sopHash, sopHashLength) || len(number) != bandDigits {
		return "", 0, fmt.Errorf("%w: not a chunk key", ErrInvalidKey)
	}
	parsed, err := strconv.ParseUint(number, 10, 16)
	if err != nil {
		return "", 0, fmt.Errorf("%w: band is not a number", ErrInvalidKey)
	}
	return sopHash, int(parsed), nil
}

func isLowerHex(text string, length int) bool {
	return len(text) == length && strings.Trim(text, "0123456789abcdef") == ""
}

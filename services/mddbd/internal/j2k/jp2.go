package j2k

import (
	"bytes"
	"encoding/binary"
)

// jp2Signature is the first box of a JP2 file (Annex I.5.1).
var jp2Signature = []byte{0, 0, 0, 12, 'j', 'P', ' ', ' ', 0x0D, 0x0A, 0x87, 0x0A}

// unwrap returns the codestream of a JP2 file, and any other data unchanged.
func unwrap(data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, jp2Signature) {
		return data, nil
	}
	for len(data) >= 8 {
		length, header := uint64(binary.BigEndian.Uint32(data)), uint64(8)
		kind := string(data[4:8])
		switch {
		case length == 1 && len(data) >= 16:
			length, header = binary.BigEndian.Uint64(data[8:]), 16
		case length == 0:
			length = uint64(len(data)) // the last box extends to the end
		}
		if length < header || length > uint64(len(data)) {
			break
		}
		if kind == "jp2c" {
			return data[header:length], nil
		}
		data = data[length:]
	}
	return nil, malformed("the JP2 file holds no codestream")
}

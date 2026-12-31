package segmenter

import (
	"compress/gzip"
	"context"
	"encoding/binary"
	"io"

	json "mddb/internal/jsonx"
	"mddb/internal/segment"
)

// Volume is what is sent: the values of a series in HU and where they lie.
type Volume struct {
	Grid   Grid
	Reader segment.SliceReader
	// Padding is the value of pixels that are no part of the picture; nil for
	// none. Outside is sent for them.
	Padding *int16
}

// job is the first line of a request.
type job struct {
	ContractVersion int    `json:"contractVersion"`
	JobID           string `json:"jobId"`
	Unit            string `json:"unit"`
	DataType        string `json:"dataType"`
	Grid            Grid   `json:"grid"`
}

// write sends the first line and then the values, slice by slice and row by row,
// all of it packed with gzip. One slice is in memory at a time.
func (v *Volume) write(ctx context.Context, w io.Writer, jobID string) error {
	packed, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)                         // the level is valid
	head, _ := json.Marshal(job{ContractVersion, jobID, "HU", "int16", v.Grid}) // numbers and strings: always encodes
	if _, err := packed.Write(append(head, '\n')); err != nil {
		return err
	}
	values := make([]int16, v.Grid.Rows*v.Grid.Columns)
	data := make([]byte, 0, 2*len(values))
	for slice := range v.Grid.Slices {
		if err := v.Reader.ReadSlice(ctx, slice, values); err != nil {
			return err
		}
		data = data[:0]
		for _, value := range values {
			if v.Padding != nil && value == *v.Padding {
				value = Outside
			}
			data = binary.LittleEndian.AppendUint16(data, uint16(value)) // #nosec G115 -- the bits of the value
		}
		if _, err := packed.Write(data); err != nil {
			return err
		}
	}
	return packed.Close()
}

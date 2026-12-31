package vector

import (
	"encoding/binary"

	"mddb/internal/storage"
)

// Reading a quantized section (SRCH-023); its layout is in
// persist_quantized.go. Nothing is allocated for a count or a size before it
// is checked against the bytes the file still has.

const (
	// persistMaxQuantDims bounds a dimension count read from a section.
	persistMaxQuantDims = 1 << 20
	// persistQuantFixed is the size of an entry's fields between its key and
	// its payload.
	persistQuantFixed = 8 + 1 + 4 + 4 + 4 + 4
	// quantArenaBytes and quantArenaItems are how much decoded entries
	// allocate at a time. Payloads of one block are freed together, so a
	// block is small beside a collection and large beside a payload.
	quantArenaBytes = 1 << 16
	quantArenaItems = 256
)

// quantizedSection is a quantized section decoded from a checkpoint.
type quantizedSection struct {
	entries []quantizedEntry
}

// decodeQuantizedSection reads a quantized section. Keys must ascend, as
// they are written, which also rules out two entries for one document.
func decodeQuantizedSection(d *persistDecoder) *quantizedSection {
	s := &quantizedSection{}
	var mem quantArena
	n := d.count(d.u64(), 4+persistQuantFixed)
	last := ""
	for i := range n {
		id := d.str()
		if i > 0 && id <= last {
			d.fail(corruptf("the quantized entry of document %s is out of order", storage.KeyRef(BaseDocID(id))))
		}
		item := mem.item(n - i)
		size := decodeQuantizedHead(d, item)
		if d.err != nil {
			break
		}
		item.Data = mem.payload(d, size)
		s.entries = append(s.entries, quantizedEntry{id: id, item: item})
		last = id
	}
	return s
}

// decodeQuantizedHead reads an entry's fixed fields into item and returns the
// size of the payload that follows, which has to be the size its type and
// dimensions make.
func decodeQuantizedHead(d *persistDecoder, item *storedQuantized) int {
	head := d.fixed(persistQuantFixed)
	if d.err != nil {
		return 0
	}
	item.fingerprint = binary.LittleEndian.Uint64(head)
	item.Min = readFloat32LE(head[9:])
	item.Max = readFloat32LE(head[13:])
	item.Dims = int(readUint32LE(head[17:]))
	size, want := int(readUint32LE(head[21:])), item.Dims
	switch head[8] {
	case 1:
		item.Type = QuantInt8
	case 2:
		item.Type = QuantInt4
		want = (item.Dims + 1) / 2
	default:
		d.fail(corruptf("quantization type %d", head[8]))
		return 0
	}
	if item.Dims < 1 || item.Dims > persistMaxQuantDims || size != want {
		d.fail(corruptf("%s payload of %d bytes for %d dimensions", item.Type, size, item.Dims))
	}
	if !usableCalibration(item.Min, item.Max) {
		d.fail(corruptf("calibration of %v to %v", item.Min, item.Max))
	}
	return size
}

// quantArena allocates decoded items and payloads in blocks: one allocation
// for hundreds of vectors instead of two for each.
type quantArena struct {
	items []storedQuantized
	bytes []byte
}

// item returns a zero item; left is how many are still to come.
func (a *quantArena) item(left int) *storedQuantized {
	if len(a.items) == cap(a.items) {
		a.items = make([]storedQuantized, 0, min(left, quantArenaItems))
	}
	a.items = a.items[:len(a.items)+1]
	return &a.items[len(a.items)-1]
}

// payload reads size bytes. One that would leave much of a block unused gets
// an allocation of its own.
func (a *quantArena) payload(d *persistDecoder, size int) []byte {
	size = d.count(uint64(size), 1) // #nosec G115 -- at most persistMaxQuantDims
	if size > quantArenaBytes/8 {
		return d.bytes(size)
	}
	if cap(a.bytes)-len(a.bytes) < size {
		a.bytes = make([]byte, 0, min(d.r.left, quantArenaBytes))
	}
	start := len(a.bytes)
	a.bytes = a.bytes[:start+size]
	p := a.bytes[start:len(a.bytes):len(a.bytes)]
	d.read(p)
	return p
}

package main

import (
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
)

// Uploads made to cost more than they should.

// impClaiming is an image that says it has 4000 frames and is as long as they
// would be, but ends after the first.
func impClaiming(n int) []byte {
	f := impFile(1, dicomElement{0x0008, 0x0018, "UI", fmt.Sprintf("2.25.7%06d", n)}, dicomElement{0x0028, 0x0008, "IS", "4000"})
	return impAnnounce(f, 2*6*4000)
}

// impAnnounce changes the length a file gives for its pixels.
func impAnnounce(f []byte, length int) []byte {
	at := bytes.LastIndex(f, []byte("OW\x00\x00"))
	copy(f[at+4:], []byte{byte(length), byte(length >> 8), byte(length >> 16), byte(length >> 24)}) // #nosec G115 -- the bytes of it
	return f
}

// impAllocated is how much memory f allocates in all.
func impAllocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// Headers that claim many frames are refused before anything is made for each
// frame, whether they come together or next to a stored series.
func TestDicomImportClaimedFrames(t *testing.T) {
	s := impServer(t)
	impWant(t, impUpload(t, s, nil, impFile(1)), 200)
	entries := make([]impEntry, 300)
	for i := range entries {
		entries[i] = impEntry{fmt.Sprint(i), impClaiming(i)}
	}
	z := impZip(t, entries...)
	if n := impAllocated(func() {
		allOf(t, "the error", impWant(t, impUpload(t, s, nil, z), 413).Error, "more than 4000 slices")
	}); n > 60<<20 {
		t.Errorf("%d MiB allocated", n>>20)
	}
	// Two such images are kept as headers and refused with the same words.
	allOf(t, "the error", impWant(t, impUpload(t, s, nil, impClaiming(1), impClaiming(2)), 413).Error, "more than 4000 slices")
	impMeta(t, impDoc(t, s, impSeriesKey), "sliceCount", "1")
	// The stored slices count as well.
	full := impClaiming(9)
	full = append(full, make([]byte, 2*6*3999)...)
	allOf(t, "the error", impWant(t, impUpload(t, s, nil, full), 413).Error, "more than 4000 slices")

	im := &dicomImport{s: s, req: &dicomImportRequest{subjectID: "S"}, result: &dicomImportResult{}}
	inv, err := im.readDicomHeaders(t.Context(), []dicomFile{impSource(1, impClaiming(1), nil), impSource(2, impClaiming(2), nil), impSource(3, impClaiming(3), nil), impSource(4, impClaiming(4), nil)})
	if err != nil {
		t.Fatal(err)
	}
	if series := inv.studies[0].series[0]; series.frames != 12_000 || series.images != nil {
		t.Errorf("%d images of %d frames are kept", len(series.images), series.frames)
	}
}

// What is kept of a header does not keep the padding around it in memory.
func TestDicomImportKeepsNoPadding(t *testing.T) {
	const files = 2000
	pad := strings.Repeat(" ", 4000)
	im := &dicomImport{s: impServer(t), req: &dicomImportRequest{subjectID: "S"}, result: &dicomImportResult{}}
	sources := make([]dicomFile, files)
	for i := range sources {
		// Made when it is read, so that only what is kept is measured.
		sources[i] = dicomFile{entry: i, open: func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(impFile(1,
				dicomElement{0x0008, 0x0018, "UI", pad + fmt.Sprintf("2.25.8%06d", i)}, dicomElement{0x0008, 0x0060, "CS", pad + "CT"},
				dicomElement{0x0018, 0x1210, "SH", pad + "B30f"}, dicomElement{0x0020, 0x0052, "UI", pad + "2.25.9"},
				dicomElement{0x0028, 0x0004, "CS", pad + "MONOCHROME2"}, dicomElement{0x0028, 0x1054, "LO", pad + "HU"}))), nil
		}}
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	inv, err := im.readDicomHeaders(t.Context(), sources)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if n := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) / files; n > 4000 { // #nosec G115 -- small
		t.Errorf("%d bytes are kept of every header", n)
	}
	runtime.KeepAlive(inv)
}

// An image beyond every detector is not loaded; the largest real ones are.
func TestDicomImportImageLimit(t *testing.T) {
	const plate, spine = 5486 * 6858, 3500 * 12_900 // see dicomMaxImagePixels
	if plate > dicomMaxImagePixels || spine > dicomMaxImagePixels {
		t.Error("a real radiograph is refused")
	}
	s := impServer(t)
	const side = 11584 // below the general limit of package dicom
	size := []dicomElement{{0x0028, 0x0010, "US", uint16Value(side)}, {0x0028, 0x0011, "US", uint16Value(side)}}
	huge := impAnnounce(impFile(1, size...), 2*side*side)
	var r *dicomSeriesResult
	if n := impAllocated(func() { r = impWant(t, impUpload(t, s, nil, huge), 200).Studies[0].Series[0] }); n > 20<<20 {
		t.Errorf("%d MiB allocated", n>>20)
	}
	if r.HasPixels || !strings.Contains(r.Reason, "limit exceeded: too many pixels") {
		t.Errorf("%+v", r)
	}
}

// The frame that is stored is allocated once, in its own size.
func TestDicomImportBuffer(t *testing.T) {
	const side = 1024
	s := impServer(t)
	im := &dicomImport{s: s, req: &dicomImportRequest{collection: "docs", subjectID: "S"}, result: &dicomImportResult{}}
	inv, err := im.readDicomHeaders(t.Context(), []dicomFile{impSource(1, impFile(1, dicomElement{0x0028, 0x0010, "US", uint16Value(side)},
		dicomElement{0x0028, 0x0011, "US", uint16Value(side)}, dicomElement{0x7FE0, 0x0010, "OW", strings.Repeat("\x01\x02", side*side)}), nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := im.importStudy(t.Context(), inv.studies[0]); err != nil || im.result.added != 1 {
		t.Fatalf("%v %+v", err, im.result)
	}
	if n := cap(im.buffer); n < side*side || n > side*side*21/20 {
		t.Errorf("a buffer of %d values for %d", n, side*side)
	}
}

// impDeflated is a file in the deflated transfer syntax with so many private
// bytes before the image.
func impDeflated(t *testing.T, n, private int) []byte {
	t.Helper()
	var body []byte
	for _, e := range impSlice(n) {
		if e.group == 0x0010 && private > 0 {
			body = append(body, 0x09, 0, 0x01, 0x10, 'U', 'N', 0, 0, byte(private), byte(private>>8), byte(private>>16), byte(private>>24)) // #nosec G115 -- the bytes of it
			body = append(body, make([]byte, private)...)
			private = 0
		}
		body = e.appendTo(body, true)
	}
	file := append(make([]byte, 128), "DICM"...)
	file = dicomElement{0x0002, 0x0010, "UI", "1.2.840.10008.1.2.1.99"}.appendTo(file, true)
	out := bytes.NewBuffer(file)
	w, err := flate.NewWriter(out, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write(body)
	_ = w.Close()
	return out.Bytes()
}

// What a deflated file inflates to is bounded for each file and counts for
// the upload.
func TestDicomImportDeflated(t *testing.T) {
	s := impServer(t)
	impWant(t, impUpload(t, s, nil, impDeflated(t, 1, 0), impDeflated(t, 2, 500_000)), 200)
	a := impWant(t, impUpload(t, s, nil, impDeflated(t, 3, 2<<20)), 400)
	allOf(t, "the error", a.Error, "limit exceeded")
	if n := len(impStored(t, s, impSeriesKey)); n != 2 {
		t.Errorf("%d slices", n)
	}

	big := impDeflated(t, 1, 900_000)
	s.Dicom.MaxUploadBytes = 300_000 // 2.4 MB unpacked, two and a half such headers
	plain := impWant(t, impUpload(t, s, nil, big, big, big), 413)
	zipped := impWant(t, impUpload(t, s, nil, impZip(t, impEntry{"1", big}, impEntry{"2", big}, impEntry{"3", big})), 413)
	for _, a := range []impAnswer{plain, zipped} {
		allOf(t, "the error", a.Error, "too large when unpacked", dicomMaxUploadBytesEnv)
	}
}

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
)

// Where the files of an import come from: the parts of an upload, or the
// entries of a ZIP among them. A file is known by its number only; its name is
// neither read, stored nor reported, and nothing is written to disk under it.

const (
	// dicomMaxEntries is how many files one upload may hold, those in ZIPs
	// included.
	dicomMaxEntries = 20_000
	// dicomMaxZipDirectory bounds the table of contents of a ZIP, which is
	// read into memory as a whole: about 400 bytes for each of
	// dicomMaxEntries.
	dicomMaxZipDirectory = 8 << 20
	// dicomMaxInflation is how much more data than MDDB_DICOM_MAX_UPLOAD_BYTES
	// the files of one upload may unpack to. Images shrink to a third or so.
	dicomMaxInflation = 8

	zipMagic = "PK\x03\x04"
)

var (
	errDicomTooManyFiles = dicomErrorf(http.StatusRequestEntityTooLarge, "the upload holds more than %d files", dicomMaxEntries)
	errDicomInflated     = dicomErrorf(http.StatusRequestEntityTooLarge,
		"the upload is too large when unpacked: more than %d times %s", dicomMaxInflation, dicomMaxUploadBytesEnv)
	errZipDirectory = errors.New("the directory of the ZIP is too large")
)

// dicomPart is an uploaded file that is DICOM, or a ZIP that holds DICOM.
type dicomPart struct {
	header *multipart.FileHeader
	// number is its place among the uploaded files, counted from 1.
	number int
	zip    bool
}

// dicomFile is one file to import.
type dicomFile struct {
	// entry counts from 1: the place in the ZIP number archive, or, when
	// archive is 0, among the uploaded files.
	archive, entry int
	open           func() (io.ReadCloser, error)
	// left is the budget of the upload for data that is unpacked, see
	// dicomSources.
	left *int64
}

// splitDicomUploads takes the DICOM files and the ZIPs that hold DICOM out of
// an upload, by their content. With the module off all files are ordinary.
func (s *Server) splitDicomUploads(files []*multipart.FileHeader) (ordinary []*multipart.FileHeader, parts []dicomPart) {
	if !s.featureEnabled(FeatureDicom) {
		return files, nil
	}
	for i, fh := range files {
		if part, ok := dicomPartOf(fh, i+1); ok {
			parts = append(parts, part)
			continue
		}
		ordinary = append(ordinary, fh)
	}
	return ordinary, parts
}

// dicomPartOf looks into one uploaded file. One that cannot be read is left to
// the ordinary upload, which reports it.
func dicomPartOf(fh *multipart.FileHeader, number int) (dicomPart, bool) {
	f, err := fh.Open()
	if err != nil {
		return dicomPart{}, false
	}
	defer func() { _ = f.Close() }()
	part := dicomPart{header: fh, number: number}
	head := readHead(f)
	if isDicomFile(head) {
		return part, true
	}
	part.zip = bytes.HasPrefix(head, []byte(zipMagic)) && zipHoldsDicom(f, fh.Size)
	return part, part.zip
}

// readHead reads what isDicomFile needs; less when the file is shorter or
// cannot be read further.
func readHead(r io.Reader) []byte {
	head, _ := io.ReadAll(io.LimitReader(r, dicomHeadBytes))
	return head
}

// zipHoldsDicom reports whether any entry of a ZIP is DICOM.
func zipHoldsDicom(r io.ReaderAt, size int64) bool {
	z, err := openBoundedZip(r, size)
	if err != nil {
		return false
	}
	for _, f := range z.File[:min(len(z.File), dicomMaxEntries)] {
		if f.FileInfo().IsDir() {
			continue
		}
		entry, err := f.Open()
		if err != nil {
			continue
		}
		head := readHead(entry)
		_ = entry.Close()
		if isDicomFile(head) {
			return true
		}
	}
	return false
}

// openBoundedZip opens a ZIP whose directory is at most dicomMaxZipDirectory
// long. The number of entries a ZIP states is not to be trusted, so what is
// read is counted.
func openBoundedZip(r io.ReaderAt, size int64) (*zip.Reader, error) {
	bounded := &boundedReaderAt{r: r, left: dicomMaxZipDirectory}
	z, err := zip.NewReader(bounded, size)
	bounded.left = math.MaxInt64 // the entries have limits of their own
	return z, err
}

// boundedReaderAt fails after left bytes. It is not for concurrent use.
type boundedReaderAt struct {
	r    io.ReaderAt
	left int64
}

func (b *boundedReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if b.left -= int64(len(p)); b.left < 0 {
		return 0, errZipDirectory
	}
	return b.r.ReadAt(p, off)
}

// dicomSources are the opened parts of an upload and the files in them.
type dicomSources struct {
	files   []dicomFile
	closers []io.Closer
	// left is how many bytes the ZIPs and the deflated files, whose data set
	// is compressed in the file itself, may still unpack to.
	left int64
}

func (d *dicomSources) close() {
	for _, c := range d.closers {
		_ = c.Close()
	}
}

// openDicomParts lists the files of the parts, each at most maxBytes long. The
// caller closes the result, also after an error.
func openDicomParts(parts []dicomPart, maxBytes int64) (*dicomSources, error) {
	d := &dicomSources{left: math.MaxInt64}
	if maxBytes < math.MaxInt64/dicomMaxInflation {
		d.left = maxBytes * dicomMaxInflation
	}
	for _, part := range parts {
		if part.header.Size > maxBytes {
			return d, dicomErrorf(http.StatusRequestEntityTooLarge,
				"uploaded file %d is too large: more than %d bytes (%s)", part.number, maxBytes, dicomMaxUploadBytesEnv)
		}
		if !part.zip {
			d.files = append(d.files, dicomFile{entry: part.number, left: &d.left, open: func() (io.ReadCloser, error) { return part.header.Open() }})
		} else if err := d.addZip(part); err != nil {
			return d, err
		}
		if len(d.files) > dicomMaxEntries {
			return d, errDicomTooManyFiles
		}
	}
	return d, nil
}

// addZip lists the entries of a ZIP. They are numbered in the order of its
// directory, folders counted.
func (d *dicomSources) addZip(part dicomPart) error {
	f, err := part.header.Open()
	if err != nil {
		return dicomInvalid("uploaded file %d cannot be read", part.number)
	}
	d.closers = append(d.closers, f)
	z, err := openBoundedZip(f, part.header.Size)
	if err != nil {
		return dicomInvalid("uploaded file %d is not a readable ZIP", part.number)
	}
	if len(z.File) > dicomMaxEntries {
		return errDicomTooManyFiles
	}
	for i, entry := range z.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		d.files = append(d.files, dicomFile{archive: part.number, entry: i + 1, left: &d.left, open: func() (io.ReadCloser, error) {
			r, err := entry.Open()
			if err != nil {
				return nil, err
			}
			return &inflatedReader{ReadCloser: r, left: &d.left}, nil
		}})
	}
	return nil
}

// inflatedReader counts what a ZIP entry or a deflated file unpacks to against
// the budget all files of the upload share.
type inflatedReader struct {
	io.ReadCloser

	left *int64
}

func (r *inflatedReader) Read(p []byte) (int, error) {
	if *r.left <= 0 {
		return 0, errDicomInflated
	}
	n, err := r.ReadCloser.Read(p[:min(int64(len(p)), *r.left)])
	*r.left -= int64(n)
	return n, err
}

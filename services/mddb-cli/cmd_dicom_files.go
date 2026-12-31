package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"os"
	"path/filepath"
)

// The local side of a DICOM import: which files are sent, in which requests,
// and how they are written into one.

// A request is closed at whichever limit comes first. The server refuses a
// form of more than 1000 parts and an upload of about 1000 MiB, and spools
// what it receives to disk, so both stay well below. A larger file goes in a
// request of its own, under the server's per-file limit.
const (
	dicomRequestFiles = 500
	dicomRequestBytes = 256 << 20
)

const (
	dicomPreambleBytes = 128 // free for any use, before the magic
	dicomMagic         = "DICM"
	zipMagic           = "PK\x03\x04"
)

// dicomFile is one file to send. name is relative to the source's root and
// stays on this side.
type dicomFile struct {
	name string
	size int64
}

// dicomSource is the directory or file named by the user. Every read goes
// through root, which refuses a path that leads out of the directory, also
// when a file is replaced by a link during the import.
type dicomSource struct {
	root       *os.Root
	ext        string // extension of the names sent: .dcm or .zip
	files      []dicomFile
	notDicom   int // files without the DICOM magic
	notRegular int // links, pipes, devices
}

func (s *dicomSource) close() { _ = s.root.Close() }

// openDicomSource finds the files to send at path. Nothing to send is an
// error.
func openDicomSource(path string) (*dicomSource, error) {
	// The user may name a link; only links inside the directory are left out.
	info, statErr := os.Stat(path)
	path, linkErr := filepath.EvalSymlinks(path)
	if err := cmp.Or(statErr, linkErr); err != nil {
		return nil, err
	}
	dir := path
	if !info.IsDir() {
		dir = filepath.Dir(path)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	s := &dicomSource{root: root, ext: ".dcm"}
	if info.IsDir() {
		err = s.scan()
	} else {
		err = s.single(filepath.Base(path), info)
	}
	if err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

// single takes the one file the user named: a ZIP, or a DICOM file.
func (s *dicomSource) single(name string, info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is neither a directory nor a regular file", name)
	}
	head, err := s.head(name)
	if err != nil {
		return err
	}
	switch {
	case isDicomHead(head):
	case len(head) >= len(zipMagic) && string(head[:len(zipMagic)]) == zipMagic:
		s.ext = ".zip"
	default:
		return fmt.Errorf("%s is neither a ZIP nor a DICOM file", name)
	}
	s.files = []dicomFile{{name: name, size: info.Size()}}
	return nil
}

// scan collects the DICOM files of the directory in name order. A file that
// cannot be read ends the import: a series would silently lack a slice.
func (s *dicomSource) scan() error {
	err := fs.WalkDir(s.root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			s.notRegular++
			return nil
		}
		info, infoErr := entry.Info()
		head, headErr := s.head(name)
		if err := cmp.Or(infoErr, headErr); err != nil {
			return err
		}
		if !isDicomHead(head) {
			s.notDicom++
			return nil
		}
		s.files = append(s.files, dicomFile{name: name, size: info.Size()})
		return nil
	})
	if err == nil && len(s.files) == 0 {
		err = fmt.Errorf("no DICOM files found (%s)", s.skipped())
	}
	return err
}

// skipped says what a scan left out.
func (s *dicomSource) skipped() string {
	return fmt.Sprintf("skipped %d file(s) that are not DICOM, %d link(s) or special file(s)", s.notDicom, s.notRegular)
}

// head reads as much of a file as it takes to recognise it.
func (s *dicomSource) head(name string) ([]byte, error) {
	f, err := s.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, int64(dicomPreambleBytes+len(dicomMagic))))
}

func isDicomHead(head []byte) bool {
	return len(head) >= dicomPreambleBytes+len(dicomMagic) && string(head[dicomPreambleBytes:dicomPreambleBytes+len(dicomMagic)]) == dicomMagic
}

func dicomBytes(files []dicomFile) int64 {
	var total int64
	for _, f := range files {
		total += f.size
	}
	return total
}

// groupDicomFiles cuts files, in their order, into requests of at most
// maxBytes and maxFiles.
func groupDicomFiles(files []dicomFile, maxBytes int64, maxFiles int) [][]dicomFile {
	var groups [][]dicomFile
	start, size := 0, int64(0)
	for i, f := range files {
		if i > start && (size+f.size > maxBytes || i-start == maxFiles) {
			groups = append(groups, files[start:i])
			start, size = i, 0
		}
		size += f.size
	}
	return append(groups, files[start:])
}

// multipart returns the upload of batch as it is read from disk: the fields
// first, then the files under neutral names numbered from 1. stop ends the
// writer and waits for it, so no file is open afterwards.
func (s *dicomSource) multipart(batch []dicomFile, fields [][2]string) (body io.Reader, contentType string, stop func()) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = pw.CloseWithError(errors.Join(s.writeParts(mw, batch, fields), mw.Close()))
	}()
	return pr, mw.FormDataContentType(), func() {
		_ = pr.Close()
		<-done
	}
}

func (s *dicomSource) writeParts(mw *multipart.Writer, batch []dicomFile, fields [][2]string) error {
	for _, field := range fields {
		if err := mw.WriteField(field[0], field[1]); err != nil {
			return err
		}
	}
	for i, f := range batch {
		if err := s.writePart(mw, fmt.Sprintf("file-%06d%s", i+1, s.ext), f.name); err != nil {
			return err
		}
	}
	return nil
}

func (s *dicomSource) writePart(mw *multipart.Writer, sentName, name string) error {
	f, err := s.root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	part, err := mw.CreateFormFile("files[]", sentName)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f)
	return err
}

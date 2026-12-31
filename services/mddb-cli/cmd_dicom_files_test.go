package main

import (
	"bytes"
	"io"
	"io/fs"
	"mime/multipart"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenDicomSourceRefuses(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, []byte("notes"), dir, "only", "notes.dcm")
	for path, want := range map[string]string{
		filepath.Join(dir, "missing"):           "missing",
		filepath.Join(dir, "only"):              "no DICOM files found (skipped 1 file(s)",
		filepath.Join(dir, "only", "notes.dcm"): "neither a ZIP nor a DICOM file",
	} {
		if _, _, err := runDicomCLI(t, "http://127.0.0.1:0", path, "-c", "scans"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", path, err, want)
		}
	}
}

// Links are left out wherever they lead; the argument itself may be one.
func TestDicomScanDoesNotFollowLinks(t *testing.T) {
	outside := t.TempDir()
	secret := writeTestFile(t, fakeDicom("outside"), outside, "IM1")
	dir := t.TempDir()
	writeTestFile(t, fakeDicom("inside"), dir, "IM1")
	for link, to := range map[string]string{"file": secret, "dir": outside} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
	named := filepath.Join(t.TempDir(), "named")
	if err := os.Symlink(dir, named); err != nil {
		t.Fatal(err)
	}
	src, err := openDicomSource(named)
	if err != nil {
		t.Fatal(err)
	}
	defer src.close()
	if len(src.files) != 1 || src.files[0].name != "IM1" || src.notRegular != 2 {
		t.Errorf("files %v, %d not regular", src.files, src.notRegular)
	}
	// A file replaced by a link after the scan is not read either.
	src.files[0].name = "file"
	body, _, stop := src.multipart(src.files, nil)
	defer stop()
	if _, err := io.ReadAll(body); err == nil {
		t.Error("a link out of the directory was followed")
	}
}

func TestDicomSourceRefusesASpecialFile(t *testing.T) {
	// A short directory: a socket's path is limited to about 100 bytes.
	dir, err := os.MkdirTemp("", "dcm")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	defer func() { _ = l.Close() }()
	info, err := os.Lstat(path)
	if err != nil || info.Mode().IsRegular() {
		t.Skipf("a socket is not a special file here: %v", err)
	}
	if _, err := openDicomSource(path); err == nil || !strings.Contains(err.Error(), "neither a directory nor a regular file") {
		t.Errorf("err = %v", err)
	}
}

// A file that cannot be read ends the import instead of leaving a gap.
func TestDicomSourceReportsUnreadableFiles(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, fakeDicom("one"), dir, "sub", "IM1")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(path); err == nil {
		_ = f.Close()
		t.Skip("permissions do not stop this user from reading")
	}
	for _, arg := range []string{dir, path} {
		if _, err := openDicomSource(arg); err == nil {
			t.Errorf("%s: an unreadable file was passed over", arg)
		}
	}
	sub := filepath.Dir(path)
	if err := os.Chmod(sub, 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(sub, 0o700) }() // #nosec G302 -- a directory, so that TempDir can remove it
	for _, arg := range []string{dir, sub, path} {
		if _, err := openDicomSource(arg); err == nil {
			t.Errorf("%s: an unreadable directory was passed over", arg)
		}
	}
}

func TestGroupDicomFiles(t *testing.T) {
	sizes := func(groups [][]dicomFile) (out [][]int64) {
		for _, g := range groups {
			var s []int64
			for _, f := range g {
				s = append(s, f.size)
			}
			out = append(out, s)
		}
		return out
	}
	files := []dicomFile{{size: 4}, {size: 6}, {size: 1}, {size: 50}, {size: 1}, {size: 1}, {size: 1}, {size: 1}}
	got := sizes(groupDicomFiles(files, 10, 3))
	if want := [][]int64{{4, 6}, {1}, {50}, {1, 1, 1}, {1}}; !jsonEqual(got, want) {
		t.Errorf("groups = %v, want %v", got, want)
	}
}

// brokenWriter fails after room bytes.
type brokenWriter struct{ room int }

func (w *brokenWriter) Write(p []byte) (int, error) {
	if w.room -= len(p); w.room < 0 {
		return 0, fs.ErrClosed
	}
	return len(p), nil
}

// Whatever part of the form the connection breaks in, writing ends.
func TestDicomPartsStopOnAWriteError(t *testing.T) {
	path := writeTestFile(t, fakeDicom("one"), t.TempDir(), "IM1")
	src, err := openDicomSource(path)
	if err != nil {
		t.Fatal(err)
	}
	defer src.close()
	fields := dicomTarget{collection: "scans"}.fields()
	var whole bytes.Buffer
	if err := src.writeParts(multipart.NewWriter(&whole), src.files, fields); err != nil {
		t.Fatal(err)
	}
	for room := range whole.Len() {
		if err := src.writeParts(multipart.NewWriter(&brokenWriter{room}), src.files, fields); err == nil {
			t.Fatalf("no error with room for %d of %d bytes", room, whole.Len())
		}
	}
}

package main

import (
	"bufio"
	"net"
	neturl "net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"mddb/internal/segmenter"
)

const smtExampleDir = "../../examples/dicom-segmenter"

// smtPython runs the example with the Python of this machine; it needs no
// packages.
func smtPython(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err == nil {
		err = exec.CommandContext(t.Context(), python, "-c", "import sys; sys.exit(sys.version_info < (3, 10))").Run() // #nosec G204 -- fixed
	}
	if err != nil {
		t.Skip("no Python from 3.10 on")
	}
	cmd := exec.CommandContext(t.Context(), python, append([]string{"-B"}, args...)...) // #nosec G204 -- the example of this repository
	cmd.Dir = smtExampleDir
	return cmd
}

func TestSegmenterExampleItself(t *testing.T) {
	if out, err := smtPython(t, "-m", "unittest").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}

// A series goes to the example service and comes back as a mask with vectors.
func TestSegmenterExample(t *testing.T) {
	s, _ := smtServer(t)
	cmd := smtPython(t, "service.py")
	cmd.Env = append(os.Environ(), "SEGMENTER_TOKEN=word", "SEGMENTER_PORT=0", "SEGMENTER_HOST=127.0.0.1")
	log, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	lines := bufio.NewScanner(log)
	if !lines.Scan() {
		t.Fatal("the service did not start")
	}
	// The service writes "listening on <host>, port <port>".
	_, where, _ := strings.Cut(lines.Text(), "listening on ")
	host, port, _ := strings.Cut(where, ", port ")
	url := (&neturl.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}).String()
	go func() {
		for lines.Scan() { // so that the service can go on writing
		}
	}()
	s.Dicom.Segmenter.Config = segmenter.Config{URL: url, Token: "word"}
	status, err := s.segmenterStatus(t.Context(), &dicomSegmenterRequest{Collection: "docs"})
	if err != nil || !status.Ready || status.Model.ID != "threshold-example" {
		t.Fatalf("%v %+v", err, status)
	}
	job := smtRun(t, s, smtSeries)
	series := job.Series[0]
	if job.State != dicomJobDone || series.VectorDimension != 3 || len(series.Masks) != 1 || series.Masks[0].Structure != "model:dense" || series.Masks[0].VoxelCount != mskBoxVoxels {
		t.Errorf("%+v", job)
	}
}

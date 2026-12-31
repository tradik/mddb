package main

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const testAttachment = `{"key":"dicom/events/1/attachments/2","name":"blood.pdf","type":"application/pdf","sizeBytes":8}`

func TestDicomAttachmentsAdd(t *testing.T) {
	file := filepath.Join(t.TempDir(), "blood.pdf")
	if err := os.WriteFile(file, []byte("%PDF-1.7"), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	status := http.StatusCreated
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = []string{r.Method + " " + r.URL.Path}
		form, err := r.MultipartReader()
		for err == nil {
			var part *multipart.Part
			if part, err = form.NextPart(); err == nil {
				data, _ := io.ReadAll(part)
				got = append(got, part.FormName()+"="+part.FileName()+":"+string(data))
			}
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, testAttachment)
	}))
	defer server.Close()
	out, err := runCLI(t, server.URL, "dicom", "attachments", "add", "dicom/events/1", file, "-c", "scans")
	if err != nil || out != "dicom/events/1/attachments/2\tblood.pdf\tapplication/pdf\t8 bytes\n" {
		t.Errorf("%q %v", out, err)
	}
	want := []string{"POST /v1/dicom/attachments/add", "collection=:scans", "event=:dicom/events/1", "name=:blood.pdf", "file=blood.pdf:%PDF-1.7"}
	if len(got) != len(want) {
		t.Fatalf("sent %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sent %q, want %q", got[i], want[i])
		}
	}
	if _, err = runCLI(t, server.URL, "dicom", "attachments", "add", "dicom/events/1", file, "-c", "scans", "--name", "May.pdf"); err != nil || got[3] != "name=:May.pdf" {
		t.Errorf("sent %q %v", got, err)
	}
	if _, err = runCLI(t, server.URL, "dicom", "attachments", "add", "dicom/events/1", file+".none", "-c", "scans"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
	status = http.StatusUnsupportedMediaType
	if _, err = runCLI(t, server.URL, "dicom", "attachments", "add", "dicom/events/1", file, "-c", "scans"); err == nil {
		t.Error("a refusal is no error")
	}
}

func TestDicomAttachmentsGet(t *testing.T) {
	file := filepath.Join(t.TempDir(), "blood.pdf")
	get := func(status int, name string) (string, string, error) {
		return getDicom(t, status, "%PDF-1.7", "attachments", "get", "dicom/events/1/attachments/2", "-c", "scans", "-o", name)
	}
	out, asked, err := get(200, file)
	if err != nil || out != file+"\t8 bytes\n" || asked != "GET /v1/dicom/attachments?collection=scans&key=dicom%2Fevents%2F1%2Fattachments%2F2" {
		t.Errorf("%q %q %v", out, asked, err)
	}
	if data, _ := os.ReadFile(file); string(data) != "%PDF-1.7" {
		t.Errorf("wrote %q", data)
	}
	if _, _, err = get(200, file); !errors.Is(err, os.ErrExist) {
		t.Errorf("a file was overwritten: %v", err)
	}
	if _, _, err = get(404, file+"2"); err == nil {
		t.Error("a refusal is no error")
	}
	if _, err := os.Stat(file + "2"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refusal left a file: %v", err)
	}
}

func TestStreamImagingForm(t *testing.T) {
	broken := errors.New("no room")
	if _, err := streamImaging(http.MethodPost, "/", func(*multipart.Writer) error { return broken }, nil); !errors.Is(err, broken) {
		t.Errorf("a broken form was sent: %v", err)
	}
}

func TestDicomAttachmentsRemove(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"deleted":"dicom/events/1/attachments/2"}`, "attachments", "remove", "dicom/events/1/attachments/2", "-c", "scans")
	if err != nil || out != "removed dicom/events/1/attachments/2\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/attachments/delete", `{"collection":"scans","key":"dicom/events/1/attachments/2"}`)
	out, _, err = getDicom(t, 200, `{"events":[{"key":"dicom/events/1","date":"2024","kind":"other","attachments":[`+testAttachment+`]}]}`, "events", "list", "-c", "scans", "--subject", "s")
	if err != nil || out != "dicom/events/1\t2024\tother\n  attached:\tdicom/events/1/attachments/2\tblood.pdf\tapplication/pdf\t8 bytes\n" {
		t.Errorf("%q %v", out, err)
	}
}

func TestDicomFactsDelete(t *testing.T) {
	out, asked, err := askDicom(t, 200, `{"deleted":"dicom/facts/1"}`, "facts", "delete", "dicom/facts/1", "-c", "scans")
	if err != nil || out != "removed dicom/facts/1\n" {
		t.Errorf("%q %v", out, err)
	}
	wantAsked(t, asked, "/v1/dicom/facts/delete", `{"collection":"scans","key":"dicom/facts/1"}`)
}

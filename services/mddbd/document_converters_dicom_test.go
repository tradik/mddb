package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/http"
	"strings"
	"testing"

	json "mddb/internal/jsonx"
)

// dicomElement is one element of a synthetic DICOM file.
type dicomElement struct {
	group, element uint16
	vr, value      string
}

// appendTo writes the element, Explicit VR Little Endian or, for a file
// without a header, Implicit.
func (e dicomElement) appendTo(b []byte, explicit bool) []byte {
	value := e.value
	if len(value)%2 != 0 {
		value += " "
	}
	size := uint32(len(value)) // #nosec G115 -- a few characters
	b = binary.LittleEndian.AppendUint16(b, e.group)
	b = binary.LittleEndian.AppendUint16(b, e.element)
	switch {
	case !explicit:
		b = binary.LittleEndian.AppendUint32(b, size)
	case e.vr == "OW":
		b = binary.LittleEndian.AppendUint32(append(b, "OW\x00\x00"...), size)
	default:
		b = binary.LittleEndian.AppendUint16(append(b, e.vr...), uint16(size)) // #nosec G115 -- a few characters
	}
	return append(b, value...)
}

// testDicomFile is a DICOM Part 10 file of the elements, given in tag order.
func testDicomFile(elements ...dicomElement) []byte {
	b := append(make([]byte, 128), "DICM"...)
	b = dicomElement{0x0002, 0x0010, "UI", "1.2.840.10008.1.2.1\x00"}.appendTo(b, true)
	for _, e := range elements {
		b = e.appendTo(b, true)
	}
	return b
}

// uint16Value is a US value.
func uint16Value(v uint16) string { return string(binary.LittleEndian.AppendUint16(nil, v)) }

// ctElements are a CT slice of nobody, with every identifying and free-text
// attribute filled in.
func ctElements() []dicomElement {
	return []dicomElement{
		{0x0008, 0x0008, "CS", `ORIGINAL\PRIMARY`},
		{0x0008, 0x0018, "UI", "2.25.31337"},
		{0x0008, 0x0020, "DA", "20250110"},
		{0x0008, 0x0050, "SH", "ACC-9001"},
		{0x0008, 0x0060, "CS", "CT"},
		{0x0008, 0x0070, "LO", "ACME\n# Imaging"},
		{0x0008, 0x0080, "LO", "NOWHERE CLINIC"},
		{0x0008, 0x1030, "LO", "WORDS-STUDY"},
		{0x0008, 0x103E, "LO", "WORDS-SERIES"},
		{0x0010, 0x0010, "PN", "PHANTOM^TEST^Q^Dr"},
		{0x0010, 0x0020, "LO", "SECRET-4711"},
		{0x0010, 0x0030, "DA", "19700102"},
		{0x0018, 0x0015, "CS", "CHEST"},
		{0x0018, 0x0050, "DS", "1.25"},
		{0x0018, 0x0060, "DS", "120"},
		{0x0018, 0x1151, "IS", "200"},
		{0x0018, 0x1210, "SH", "B30f"},
		{0x0020, 0x000D, "UI", "2.25.31338"},
		{0x0020, 0x0037, "DS", `1\0\0\0\1\0`},
		{0x0028, 0x0010, "US", uint16Value(2)},
		{0x0028, 0x0011, "US", uint16Value(3)},
		{0x0028, 0x0030, "DS", `0.7\0.8`},
		{0x0028, 0x0301, "CS", "NO"},
		{0x0028, 0x1052, "DS", "-1024"},
		{0x0028, 0x1053, "DS", "1"},
		{0x7FE0, 0x0010, "OW", "PIXELPIXELPI"},
	}
}

// dicomPrivate are values of ctElements that must not leave the server.
var dicomPrivate = []string{"2.25.", "9001", "NOWHERE", "PHANTOM", "SECRET", "1970", "WORDS", "PIXELPIXEL"}

// noneOf fails for each part that text holds.
func noneOf(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(text, p) {
			t.Errorf("%s holds %q:\n%s", what, p, text)
		}
	}
}

// allOf fails for each part that text does not hold.
func allOf(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%s lacks %q:\n%s", what, p, text)
		}
	}
}

func TestIsDicomFile(t *testing.T) {
	bare := dicomElement{0x0008, 0x0018, "", "2.25.7"}.appendTo(dicomElement{0x0008, 0x0008, "", "ORIGINAL"}.appendTo(nil, false), false)
	for name, tc := range map[string]struct {
		data []byte
		want bool
	}{
		"with a header": {testDicomFile(ctElements()...), true},
		"cut header":    {testDicomFile()[:132], true},
		"without":       {bare, true},
		"long without":  {append(bare, make([]byte, 2*dicomHeadBytes)...), true},
		"text":          {[]byte("DICM is not at offset 128"), false},
		"pdf":           {[]byte("%PDF-1.4"), false},
		"empty":         {nil, false},
	} {
		if got := isDicomFile(tc.data); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestDicomToMarkdown(t *testing.T) {
	s := &Server{Dicom: dicomConfig{AllowNoAuth: true}}
	convert := func(elements ...dicomElement) string {
		t.Helper()
		c, err := convertToMarkdown("txt", testDicomFile(elements...), convertOptions{Dicom: s.dicomToMarkdown})
		if err != nil || c.Format != formatDicom || !c.Converted || c.Confidence != 1 || first(c.Meta[metaKind]) != dicomKindFile {
			t.Fatalf("%+v %v", c, err)
		}
		return c.Markdown
	}

	text := convert(ctElements()...)
	noneOf(t, "the text", text, append([]string{"\n# Imaging", "Series number"}, dicomPrivate...)...)
	allOf(t, "the text", text, "# DICOM image", "- **Modality:** CT\n", "- **Body part:** CHEST\n", "- **Study date:** 2025-01-10\n",
		"- **Image type:** ORIGINAL, PRIMARY\n", "- **Manufacturer:** ACME# Imaging\n", "- **Slice thickness:** 1.25 mm\n",
		"- **Convolution kernel:** B30f\n", "- **Tube voltage:** 120 kV\n", "- **Tube current:** 200 mA\n", "- **Contrast agent:** unknown\n",
		"- **Rows:** 2\n", "- **Columns:** 3\n", "- **Pixel spacing (row, column):** 0.7, 0.8 mm, in the patient\n",
		"- **Pixel values:** Hounsfield units\n", "- **Transfer syntax:** 1.2.840.10008.1.2.1\n", "- **Burned-in annotation:** no\n",
		"- **Has pixel data:** yes")

	s.Dicom.KeepDescriptions = true
	text = convert(ctElements()...)
	allOf(t, "with descriptions", text, "- **Study description:** WORDS-STUDY\n", "- **Series description:** WORDS-SERIES\n")
	noneOf(t, "with descriptions", text, "PHANTOM", "SECRET", "1970")

	s.Dicom.KeepDescriptions, s.Dicom.KeepIdentifiers = false, true
	text = convert(ctElements()...)
	allOf(t, "with identifiers", text, "- **Patient name:** Dr TEST Q PHANTOM\n", "- **Patient ID:** SECRET-4711\n", "- **Birth date:** 1970-01-02\n")
	noneOf(t, "with identifiers", text, "WORDS", "2.25.", "9001", "NOWHERE")

	text = convert(dicomElement{0x0010, 0x0010, "PN", "=IDEOGRAM"})
	allOf(t, "an ideographic name", text, "- **Patient name:** IDEOGRAM\n", "- **Has pixel data:** no")

	// A spacing at the detector is no anatomical size.
	text = convert(dicomElement{0x0008, 0x0060, "CS", "DX"}, dicomElement{0x0018, 0x1164, "DS", `0.1\0.1`})
	allOf(t, "an X-ray", text, "0.1, 0.1 mm, at the detector, not an anatomical size")

	// A bad attribute is a warning without its value.
	c, err := convertToMarkdown("", testDicomFile(dicomElement{0x0018, 0x0050, "DS", "SECRET"}), convertOptions{Dicom: s.dicomToMarkdown})
	if err != nil || len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "SliceThickness") {
		t.Errorf("warnings: %v %v", c.Warnings, err)
	}
	noneOf(t, "a warning", strings.Join(c.Warnings, " "), "SECRET")
}

func TestDicomToMarkdownRefuses(t *testing.T) {
	s := &Server{}
	opts := convertOptions{Dicom: s.dicomToMarkdown}
	if _, err := convertToMarkdown("dcm", testDicomFile(ctElements()...), opts); !errors.Is(err, errDicomNeedsAuth) {
		t.Errorf("without authentication: %v", err)
	}
	s.Dicom.AllowNoAuth = true
	broken := testDicomFile(ctElements()...)
	_, err := convertToMarkdown("dcm", broken[:len(broken)-140], opts)
	if err == nil || !strings.HasPrefix(err.Error(), "dcm conversion: ") {
		t.Fatalf("a cut file: %v", err)
	}
	noneOf(t, "the error", err.Error(), dicomPrivate...)
	// Content wins over the name, and a name alone makes no DICOM file.
	if c, err := convertToMarkdown("dcm", []byte(`{\rtf1 hello}`), opts); err != nil || c.Format != "rtf" {
		t.Errorf("an RTF file named .dcm: %+v %v", c, err)
	}
	if _, err := convertToMarkdown("dcm", []byte("just text"), opts); err == nil || err.Error() != "dcm conversion: not a DICOM file" {
		t.Errorf("text named .dcm: %v", err)
	}
}

// Off, a DICOM file is what it was before the module: a format without a
// converter, or binary content under another name.
func TestDicomFileWithModuleOff(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	switchModules(t, s, FeatureExtractAPI)
	data := testDicomFile(ctElements()...)
	if _, err := s.convertFile(context.Background(), "c", "dcm", data, false, imageOptions{}); !errors.Is(err, errUnsupportedFormat) ||
		err.Error() != "unsupported format: dcm (supported: "+supportedFormatsHint+")" {
		t.Errorf("dcm: %v", err)
	}
	if _, err := s.convertFile(context.Background(), "c", "txt", data, false, imageOptions{}); err == nil ||
		err.Error() != `binary content that is no format the server converts (declared "txt")` {
		t.Errorf("txt: %v", err)
	}
	code, body := extractCall(t, s, nil, "/v1/extract/process", "", data, map[string]string{"X-Filename": "scan.dcm"})
	if code != http.StatusUnsupportedMediaType || !strings.Contains(body, "unsupported format: dcm") {
		t.Errorf("extract: %d %s", code, body)
	}
	resp, err := s.ingestDocuments(context.Background(), "c", []IngestDocumentHTTP{{Key: "scan.dcm", Lang: "en", Content: data}}, IngestOptionsHTTP{})
	if err != nil || resp.Failed != 1 || !strings.HasPrefix(resp.Errors[0], "doc[0] (scan.dcm): unsupported format: dcm") {
		t.Errorf("ingest: %+v %v", resp, err)
	}
	c, err := convertToMarkdown("eml", dicomMail(data), s.convertOptions(false))
	if err != nil || len(c.Parts) != 1 || strings.Join(c.Meta["attachments"], ",") != "n.txt,PHANTOM.dcm" {
		t.Errorf("mail: %+v %v", c, err)
	}
}

// dicomMail is an email with a text file and a DICOM file named after its
// patient.
func dicomMail(data []byte) []byte {
	return mailWith("Content-Type: text/plain", "See the scan.",
		"Content-Type: text/plain\r\nContent-Disposition: attachment; filename=\"n.txt\"", "notes",
		"Content-Type: application/dicom\r\nContent-Disposition: attachment; filename=\"PHANTOM.dcm\"\r\nContent-Transfer-Encoding: base64",
		base64.StdEncoding.EncodeToString(data))
}

func TestExtractDicom(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	switchModules(t, s, FeatureExtractAPI, FeatureDicom)
	call := func(data []byte) (int, string) {
		return extractCall(t, s, nil, "/v1/extract/process", "", data, map[string]string{"X-Filename": "PHANTOM.bin"})
	}
	data := testDicomFile(ctElements()...)
	if code, body := call(data); code != http.StatusForbidden || !strings.HasPrefix(body, `{"error":"the dicom module needs authentication`) {
		t.Errorf("without authentication: %d %s", code, body)
	}
	s.Dicom.AllowNoAuth = true
	code, body := call(data)
	var doc extractDocument
	if code != http.StatusOK || json.Unmarshal([]byte(body), &doc) != nil {
		t.Fatalf("%d %s", code, body)
	}
	if doc.Metadata["source"] != "dicom" || doc.Metadata["converter"] != formatDicom || doc.Metadata[metaKind] != dicomKindFile {
		t.Errorf("metadata: %v", doc.Metadata)
	}
	allOf(t, "the answer", body, "CHEST")
	noneOf(t, "the answer", body, dicomPrivate...)
	code, body = call(data[:len(data)-100])
	if code != http.StatusUnprocessableEntity {
		t.Errorf("a cut file: %d %s", code, body)
	}
	noneOf(t, "the error", body, dicomPrivate...)
}

// An attached DICOM file is converted under its number: its name is not kept
// anywhere, also when the file cannot be read.
func TestMailDicomAttachment(t *testing.T) {
	s := &Server{Dicom: dicomConfig{AllowNoAuth: true}}
	opts := convertOptions{Dicom: s.dicomToMarkdown}
	data := testDicomFile(ctElements()...)
	c, err := convertToMarkdown("eml", dicomMail(data), opts)
	if err != nil || len(c.Parts) != 2 {
		t.Fatalf("%+v %v", c, err)
	}
	// Meta of the caller does not lift the mark that keeps it from the
	// embedding provider.
	docs := convertedDocs(c, "inbox/1", map[string][]string{metaKind: {"mail"}})
	scan := docs[2]
	if scan.Key != "inbox/1/attachments/dicom-2" || first(scan.Meta[metaKind]) != dicomKindFile || first(docs[1].Meta[metaKind]) != "mail" {
		t.Errorf("documents: %+v", docs)
	}
	for _, d := range docs {
		stored, _ := json.Marshal(d)
		noneOf(t, d.Key, string(stored), dicomPrivate...)
	}
	allOf(t, "the message", c.Markdown, "**Attachments:** n.txt, dicom-2")

	c, err = convertToMarkdown("eml", dicomMail(data[:140]), opts)
	if err != nil || len(c.Parts) != 1 || len(c.Warnings) != 1 {
		t.Fatalf("a cut file: %+v %v", c, err)
	}
	allOf(t, "the warning", c.Warnings[0], "attachment dicom-2: dcm conversion: ")
	noneOf(t, "the message", c.Markdown+c.Warnings[0], "PHANTOM")
}

func TestSyncDocumentDicom(t *testing.T) {
	s := &Server{Dicom: dicomConfig{AllowNoAuth: true}}
	got := syncFetched{body: testDicomFile(ctElements()...), meta: map[string][]string{metaKind: {"doc"}, "path": {"a"}}}
	meta, body, err := syncDocument(got, "https://example.org/scan", convertOptions{Dicom: s.dicomToMarkdown})
	if err != nil || first(meta[metaKind]) != dicomKindFile || first(meta["path"]) != "a" {
		t.Fatalf("%v %v", meta, err)
	}
	allOf(t, "the document", body, "CHEST")
}

// Ingest and the upload_file tool send DICOM to the upload; neither they nor
// the refusal keep or show the file's name.
func TestDicomRefusedByIngestAndUploadTool(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	switchModules(t, s, FeatureDicom)
	data := testDicomFile(ctElements()...)
	check := func(want string) {
		t.Helper()
		for _, d := range []IngestDocumentHTTP{
			{Key: "PHANTOM.dcm", Lang: "en", Content: data},
			{Key: "PHANTOM.txt", Lang: "en", Format: "txt", Content: data},
		} {
			rec := doRequest(t, s.handleIngest, IngestRequestHTTP{Collection: "c", Documents: []IngestDocumentHTTP{d, {Key: "ok", Lang: "en", ContentMD: "x"}}})
			var resp IngestResponseHTTP
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK || resp.Failed != 1 ||
				resp.Added+resp.Updated != 1 || !strings.HasPrefix(resp.Errors[0], "doc[0]: "+want) {
				t.Errorf("ingest: %d %s", rec.Code, rec.Body.String())
			}
			noneOf(t, "the ingest answer", rec.Body.String(), "PHANTOM")
		}
		res := mcpCall(s, "upload_file", map[string]any{"collection": "c", "lang": "en", "filename": "PHANTOM.dcm",
			"content": base64.StdEncoding.EncodeToString(data)})
		answer, _ := json.Marshal(res)
		if res["isError"] != true {
			t.Errorf("upload_file: %s", answer)
		}
		allOf(t, "the tool's answer", string(answer), want)
		noneOf(t, "the tool's answer", string(answer), "PHANTOM")
	}
	check("the dicom module needs authentication")
	s.Dicom.AllowNoAuth = true
	check("DICOM files are imported through POST /v1/upload")

	resp, err := s.ingestDocuments(context.Background(), "c", []IngestDocumentHTTP{{Key: "PHANTOM.dcm", Lang: "en", Content: []byte("text")}}, IngestOptionsHTTP{})
	if err != nil || resp.Failed != 1 || resp.Errors[0] != "doc[0]: dcm conversion: not a DICOM file" {
		t.Errorf("text named .dcm: %+v %v", resp, err)
	}
	if err := s.refuseDicomFile([]byte("text")); err != nil {
		t.Errorf("another file: %v", err)
	}
}

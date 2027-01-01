package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode"
)

// hostile holds a colour sequence, a line break, a C1 control sequence
// introducer, a direction override and a tag character beyond 16 bits.
const hostile = "\x1b[31mred\n\u009b2J\u202egpj\U000e0041"

func TestPrintable(t *testing.T) {
	for in, want := range map[string]string{
		hostile:            "\ufffd[31mred\ufffd\ufffd2J\ufffdgpj\ufffd",
		"Żółć/レントゲン 1.dcm": "Żółć/レントゲン 1.dcm",
		"bad\xffbyte":      "bad\ufffdbyte",
	} {
		if got := printable(in); got != want {
			t.Errorf("printable(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintableJSONDecodesToTheSameValue(t *testing.T) {
	raw := []byte("{\"a\":\"\u009b2J\u202e\U000e0041 Żółć\"}")
	text := printableJSON(raw)
	if want := `{"a":"\u009b2J\u202e\udb40\udc41 Żółć"}`; text != want {
		t.Errorf("%s, want %s", text, want)
	}
	var before, after map[string]string
	if err := errors.Join(json.Unmarshal(raw, &before), json.Unmarshal([]byte(text), &after)); err != nil || before["a"] != after["a"] {
		t.Errorf("%q became %q (%v)", before["a"], after["a"], err)
	}
}

// mustBePrintable fails on a rune the terminal would act on; the command's
// own lines end in "\n" and separate columns with tabs.
func mustBePrintable(t *testing.T, what, text string) {
	t.Helper()
	for _, r := range text {
		if !unicode.IsPrint(r) && r != '\n' && r != '\t' {
			t.Errorf("%s has %U: %q", what, r, text)
			return
		}
	}
}

// S-16: neither a file name nor anything the server says reaches the terminal
// with its control characters.
func TestDicomImportPrintsNoControlCharacters(t *testing.T) {
	needsControlCharactersInFileNames(t)
	dir := t.TempDir()
	writeTestFile(t, fakeDicom("one"), dir, "IM\x1b]0;x\a")
	raw, err := json.Marshal(map[string]any{
		"studies": []any{map[string]any{"key": "study" + hostile, "subjectId": "subject" + hostile, "series": []any{
			map[string]any{"key": "series" + hostile, "state": "state" + hostile, "reason": "reason" + hostile},
		}}},
		"problems": []any{map[string]any{"entry": 1, "message": "message" + hostile}},
		"errors":   []any{"plain" + hostile},
	})
	if err != nil {
		t.Fatal(err)
	}
	answer := failure{200, string(raw)}
	out, problems, err := runDicomCLI(t, newDicomServer(t, moduleOn, answer).URL, dir, "-c", "scans")
	if err != nil {
		t.Fatal(err)
	}
	mustBePrintable(t, "stdout", out)
	mustBePrintable(t, "stderr", problems)
	shown := printable(hostile)
	for _, want := range []string{"study study" + shown + "\tsubject subject" + shown + "\n", "series series" + shown + "\t", "state" + shown + ": reason" + shown + "\n"} {
		mustContain(t, out, want)
	}
	mustContain(t, problems, "! IM\ufffd]0;x\ufffd: message"+shown+"\n")
	mustContain(t, problems, "! plain"+shown+"\n")

	out, problems, err = runDicomCLI(t, newDicomServer(t, moduleOn, answer).URL, dir, "-c", "scans", "--json")
	if err != nil {
		t.Fatal(err)
	}
	mustBePrintable(t, "--json", out)
	mustBePrintable(t, "stderr with --json", problems)
	if !json.Valid([]byte(out)) {
		t.Errorf("--json printed %q", out)
	}
}

// The error of a failed import is printed too: it can carry the server's
// answer or a path.
func TestDicomImportErrorsArePrintable(t *testing.T) {
	needsControlCharactersInFileNames(t)
	dir := t.TempDir()
	image := writeTestFile(t, fakeDicom("one"), dir, "IM1")
	other := writeTestFile(t, []byte("text"), dir, "a\x1b[2Jb")
	refusing := newDicomServer(t, moduleOn, failure{400, "{\"error\":\"" + "\u009b2J" + "\"}"}, failure{400, "x\x1b[2J"}).URL
	for _, path := range []string{image, other, filepath.Join(dir, "gone\x1b[2J")} {
		_, _, err := runDicomCLI(t, refusing, path, "-c", "scans")
		if err == nil {
			t.Fatalf("%q: no error", path)
		}
		mustBePrintable(t, "the error", err.Error())
		if strings.Contains(err.Error(), "\n") {
			t.Errorf("more than one line: %q", err)
		}
	}
	if err := (printableError{os.ErrNotExist}); !errors.Is(err, os.ErrNotExist) {
		t.Error("the cause is not reachable")
	}
}

// needsControlCharactersInFileNames skips a test on Windows, where a file name
// cannot hold a control character, so no such name can reach the terminal.
func needsControlCharactersInFileNames(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows file names cannot hold control characters")
	}
}

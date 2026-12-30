package main

import (
	"cmp"
	"io"
	"math"
	"mddb/internal/storage"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// genID builds a document identifier from its parts, each normalised by
// storage.NormalizeKey — the rule the key index shares (DOC-017).
func genID(parts ...string) string {
	// Optimized ID generation without string allocations
	totalLen := 0
	for i, part := range parts {
		totalLen += len(part)
		if i < len(parts)-1 {
			totalLen++ // for '|'
		}
	}

	buf := make([]byte, 0, totalLen)
	for i, part := range parts {
		buf = storage.AppendNormalized(buf, part)
		if i < len(parts)-1 {
			buf = append(buf, '|')
		}
	}

	return string(buf)
}
func applyEnv(s string, env map[string]string) string {
	for k, v := range env {
		s = strings.ReplaceAll(s, "%%"+k+"%%", v)
	}
	return s
}
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, s)
}
func intersect(sets ...[]string) []string {
	if len(sets) == 0 {
		return nil
	}
	m := map[string]int{}
	for _, s := range sets {
		for _, id := range s {
			m[id]++
		}
	}
	out := []string{}
	for id, c := range m {
		if c == len(sets) {
			out = append(out, id)
		}
	}
	return out
}

// copyBufferSize is how much of a file is read at a time when copying it.
// 256 KiB keeps the syscall count low on database-sized files without pinning
// meaningful memory: one buffer per concurrent copy, and backups do not run
// concurrently.
const copyBufferSize = 256 << 10

func copyFile(src, dst string) error {
	// #nosec G304 -- Function intentionally copies provided path
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	// The temp file is created by os.CreateTemp in the destination's own
	// directory rather than at a fixed dst+".tmp". Two properties come from
	// that: the name is unique, so two copies to the same destination no longer
	// write through each other's temp file; and the path this function later
	// deletes is one os.CreateTemp produced, not one assembled from the
	// caller's string.
	//
	// CodeQL raises go/path-injection here and has done so at several line
	// numbers in this function (alerts #19, #20, #56, #57, #60, #61), each
	// dismissed as a false positive. It traces dst back to a request parameter and does
	// not model safeBackupPath as a barrier: it sees the filepath.Clean calls,
	// which correctly are not barriers, and not the filepath.Rel check against
	// ".." that follows them on symlink-resolved paths. Every caller passes
	// either safeBackupPath's output or the server's own database path —
	// restore_backup.go, http_handlers.go and mcp_direct_client.go twice.
	// Moving this line raises the alert again; the answer is the same.
	out, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := out.Name()
	// Clean up on every failure path. Both calls are no-ops once the copy has
	// succeeded — Close on a closed file, Remove on a path the rename has
	// emptied. Without this a copy that fails midway leaves an orphan the size
	// of whatever it managed to write, which on a restore is a partial copy of
	// the database, sitting on the filesystem that most likely just ran out of
	// room.
	defer func() {
		_ = out.Close()
		// #nosec G703 -- tmp is the name os.CreateTemp just produced, so this
		// can only unlink the file this function itself created two statements
		// ago. Its reachable set is a subset of that create's.
		_ = os.Remove(tmp)
	}()

	// GO-020: this copies whole database files during backup and restore.
	// io.Copy alone reads in 32 KiB steps with a buffer it allocates per call;
	// the pooled reader raises that to copyBufferSize and reuses the buffer
	// across every copy, so a multi-gigabyte database costs a fraction of the
	// read syscalls and no repeated allocation.
	buffered := NewZeroCopyReader(in, copyBufferSize)
	defer func() { _ = buffered.Close() }()

	if _, err = io.Copy(out, buffered); err != nil {
		_ = out.Close()
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst) // #nosec G703 -- paths are internally constructed
}

// httpFlusher resolves the http.Flusher behind w, walking Unwrap()-style
// middleware wrappers the way http.ResponseController does. GO-040: a bare
// `w.(http.Flusher)` assertion fails on any wrapper that hides Flush, which
// turned every SSE endpoint into a 500 whenever the metrics middleware was on.
func httpFlusher(w http.ResponseWriter) (http.Flusher, bool) {
	for {
		if f, ok := w.(http.Flusher); ok {
			return f, true
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil, false
		}
		w = u.Unwrap()
	}
}

// metaSortPrefix introduces a sort by a metadata key: "meta.studyDate".
const metaSortPrefix = "meta."

// metaSortKey is the metadata key a sort field names, false for any other
// field.
func metaSortKey(field string) (string, bool) {
	key, ok := strings.CutPrefix(field, metaSortPrefix)
	return key, ok && key != ""
}

// sortDocs orders docs by "addedAt", "updatedAt", "key" or "meta.<key>".
func sortDocs(docs []storage.Doc, field string, asc bool) {
	if key, ok := metaSortKey(field); ok {
		sortDocsByMeta(docs, key, asc)
		return
	}
	sort.Slice(docs, func(i, j int) bool {
		var less bool
		switch field {
		case "addedAt":
			less = docs[i].AddedAt < docs[j].AddedAt
		case "updatedAt":
			less = docs[i].UpdatedAt < docs[j].UpdatedAt
		case "key":
			less = docs[i].Key < docs[j].Key
		default:
			less = docs[i].UpdatedAt < docs[j].UpdatedAt
		}
		if asc {
			return less
		}
		return !less
	})
}

// metaSortValue is a document's value in a sort by a metadata key.
type metaSortValue struct {
	doc      storage.Doc
	text     string
	number   float64
	missing  bool
	isNumber bool
}

func newMetaSortValue(doc storage.Doc, key string) metaSortValue {
	v := metaSortValue{doc: doc}
	values := doc.Meta[key]
	if len(values) == 0 {
		v.missing = true
		return v
	}
	v.text = values[0]
	n, err := strconv.ParseFloat(v.text, 64)
	if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) { // the words "nan" and "inf" are text
		v.number, v.isNumber = n, true
	}
	return v
}

// compare orders two values: numbers by size, text as strings, and numbers
// before text. Comparing a number with text as strings instead would have no
// consistent order: 10 < 1a < 9 as text, and 9 < 10.
func (v metaSortValue) compare(w metaSortValue) int {
	switch {
	case v.isNumber && w.isNumber:
		return cmp.Compare(v.number, w.number)
	case v.isNumber:
		return -1
	case w.isNumber:
		return 1
	}
	return strings.Compare(v.text, w.text)
}

// sortDocsByMeta orders docs by the first value of a metadata key. Documents
// without the key come last in both directions, and equal ones are in the
// order of their IDs, so pages of one listing do not overlap.
func sortDocsByMeta(docs []storage.Doc, key string, asc bool) {
	values := make([]metaSortValue, len(docs))
	for i, d := range docs {
		values[i] = newMetaSortValue(d, key)
	}
	slices.SortFunc(values, func(a, b metaSortValue) int {
		c := 0
		switch {
		case a.missing != b.missing:
			if a.missing {
				return 1
			}
			return -1
		case asc:
			c = a.compare(b)
		default:
			c = b.compare(a)
		}
		return cmp.Or(c, strings.Compare(a.doc.ID, b.doc.ID))
	})
	for i := range values {
		docs[i] = values[i].doc
	}
}

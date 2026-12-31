package main

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"mddb/internal/compression"

	bolt "go.etcd.io/bbolt"
)

// e2ePrivate are the identifying values of the synthetic files, and the name
// they are uploaded under. Nothing the server says or stores may hold one.
var e2ePrivate = []string{
	"PHANTOM", "SECRET-4711", "19700102", "1970-01-02", "NOWHERE", "WORDS-", "ACC-9001", "LEAKNAME",
}

// e2eTranscript collects what the server said: its answers and its log.
type e2eTranscript struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *e2eTranscript) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *e2eTranscript) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// e2ePrivacy looks for identifying values in everything the server said, over
// all steps, and in every value it stored.
func e2ePrivacy(t *testing.T, e *e2eEnv, _ string) {
	said := map[string]string{"an answer": e.answer.String(), "the log": e.log.String()}
	if !strings.Contains(said["the log"], "http request") || !strings.Contains(said["an answer"], "dicomStudy") {
		t.Fatal("nothing was recorded")
	}
	noneOf(t, "the log", said["the log"], "2.25.")
	for what, text := range said {
		noneOf(t, what, text, e2ePrivate...)
	}
	noneStored(t, e.s, e2ePrivate...)
}

// noneStored looks for words in every key and value of the database, earlier
// versions of documents included.
func noneStored(t *testing.T, s *Server, words ...string) {
	t.Helper()
	for _, db := range s.collectionDBs() {
		if err := db.View(func(tx *bolt.Tx) error {
			return tx.ForEach(func(bucket []byte, b *bolt.Bucket) error {
				return b.ForEach(func(k, v []byte) error {
					if plain, err := compression.DecompressDoc(v); err == nil {
						v = plain
					}
					noneOf(t, "bucket "+string(bucket), string(k)+"\x00"+string(v), words...)
					return nil
				})
			})
		}); err != nil {
			t.Fatal(err)
		}
	}
}

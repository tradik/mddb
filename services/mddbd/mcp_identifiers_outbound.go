package main

import (
	"bytes"
	"errors"
	"maps"

	"mddb/internal/storage"
	"mddb/internal/webhooks"

	bolt "go.etcd.io/bbolt"
)

// What the server sends to an address an MCP client chose. An answer is not the
// only way to a document: a client can register a webhook, or make an
// automation, and be sent every document written. Webhooks and automation rules
// record that they were made over MCP (originMCP), and what they are sent has no
// identifiers, as the answers have none. Those without an origin, all from
// before it was recorded among them, were made by an operator.

// originMCP is the origin of a webhook or automation rule made over MCP.
const originMCP = webhooks.OriginMCP

var errMCPBackupIdentifiers = errors.New("this backup rule was made over MCP and sends its backups to a bucket, and the collections hold " +
	"patient identifiers: create the rule over REST, or set " + dicomMcpIdentifiersEnv + "=true to allow it")

// stripIdentifiers takes the identifiers out of metadata, stored or decoded from
// an answer, and reports whether there were any.
func stripIdentifiers[V any](meta map[string]V, keys []string) bool {
	before := len(meta)
	for _, key := range keys {
		delete(meta, key)
	}
	return len(meta) != before
}

// docForMCP is a document as an MCP client may have it: itself, or a copy
// without the identifiers.
func (s *Server) docForMCP(doc *storage.Doc) *storage.Doc {
	if doc == nil || !hasDicomKind(doc.Meta) {
		return doc
	}
	meta := maps.Clone(doc.Meta)
	if !stripIdentifiers(meta, withheldFromMCP(s.Dicom.McpIdentifiers)) {
		return doc
	}
	shown := *doc
	shown.Meta = meta
	return &shown
}

// checkMCPBackup refuses to send a backup to a bucket an MCP client chose when
// it would hold identifiers. It asks at each run, not when the rule is made: a
// study may be imported in between.
func (s *Server) checkMCPBackup(rule *AutomationRule) error {
	if rule.Origin != originMCP || rule.Backup.Target != BackupTargetS3 || s.Dicom.McpIdentifiers {
		return nil
	}
	names := rule.Backup.Collections
	if rule.Backup.allCollections() {
		live, err := s.liveCollectionNames()
		if err != nil {
			return err
		}
		names = nil
		for name := range live {
			names = append(names, name)
		}
	}
	for _, name := range names {
		held, err := s.holdsIdentifiers(name)
		if err != nil {
			return err
		}
		if held {
			return errMCPBackupIdentifiers
		}
	}
	return nil
}

// holdsIdentifiers reports whether a collection has DICOM documents and an
// identifier, in its metadata index or in an old revision: a backup holds both.
func (s *Server) holdsIdentifiers(collection string) (held bool, err error) {
	err = s.DBViewC(collection, func(tx *bolt.Tx) error {
		index := tx.Bucket(s.BucketNames.IdxMeta)
		if !indexHoldsDicom(index, collection) {
			return nil
		}
		for _, key := range dicomIdentifierKeys {
			held = held || indexHasPrefix(index, storage.MetaValuePrefix(collection, key, ""))
		}
		revisions, prefix := tx.Bucket(s.BucketNames.Rev).Cursor(), []byte("rev|"+collection+"|")
		for k, v := revisions.Seek(prefix); !held && bytes.HasPrefix(k, prefix); k, v = revisions.Next() {
			doc, err := loadDoc(v)
			if err != nil {
				return err
			}
			held = hasDicomKind(doc.Meta) && namesPatient(doc.Meta)
		}
		return nil
	})
	return held, err
}

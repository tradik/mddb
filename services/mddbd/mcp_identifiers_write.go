package main

import (
	"context"
	"errors"
	"maps"
	"slices"
)

// Writing under the rules of mcp_identifiers.go. That the kind of a DICOM
// document stays, and with it the mark that keeps its identifiers from MCP
// clients, is a rule for every client (dicom_owned.go). What is left for MCP: a
// client is not shown the identifiers, so those it leaves out are not deleted,
// also from a finding or a converted file, and those it sends are not stored and
// not compared, since a refusal would tell whether it guessed one.
//
// Every tool that writes metadata comes through here: DirectClient for single
// documents, batchMeta for add_documents_batch, ingest_documents and
// bulk_ingest_submit, applyWhere for update_where.

type identityLockKey struct{}

// lockIdentity marks what a guarded tool call does.
func (g *identifierGuard) lockIdentity(ctx context.Context) context.Context {
	if g == nil || g.open {
		return ctx
	}
	return context.WithValue(ctx, identityLockKey{}, true)
}

// identityLocked reports whether a write comes from a guarded tool call.
func identityLocked(ctx context.Context) bool { return ctx.Value(identityLockKey{}) != nil }

// lockedMeta is the metadata a write may store in place of the document with
// the given key. Outside a guarded tool call that is meta.
func (s *Server) lockedMeta(ctx context.Context, collection, key, lang string, meta map[string][]string) (map[string][]string, error) {
	if !identityLocked(ctx) {
		return meta, nil
	}
	stored, err := s.loadDocByRef(collection, key, lang)
	if errors.Is(err, errDocNotFound) {
		return keepIdentifiers(nil, meta), nil
	}
	if err != nil {
		return nil, err
	}
	return keepIdentifiers(stored.Meta, meta), nil
}

// keepIdentifiers is meta with the identifiers of a DICOM document as they are
// stored, whatever the call says about them.
func keepIdentifiers(stored, meta map[string][]string) map[string][]string {
	if !hasDicomKind(stored) && !hasDicomKind(meta) {
		return meta
	}
	kept := map[string][]string{}
	maps.Copy(kept, meta)
	stripIdentifiers(kept, dicomIdentifierKeys)
	for _, key := range dicomIdentifierKeys {
		if values := stored[key]; len(values) > 0 {
			kept[key] = values
		}
	}
	return kept
}

// namesPatient reports whether metadata holds an identifier.
func namesPatient(meta map[string][]string) bool {
	return slices.ContainsFunc(dicomIdentifierKeys, func(key string) bool { return len(meta[key]) > 0 })
}

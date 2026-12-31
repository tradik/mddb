package main

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"mddb/internal/storage"
)

// Finding the module's documents by their metadata, and putting them in order.

// dicomSubjectFilter is the metadata condition that selects a subject's
// documents; an empty body part or modality is no condition.
func dicomSubjectFilter(subjectID, bodyPart, modality string) map[string][]string {
	filter := map[string][]string{dicomMetaSubjectID: {subjectID}}
	if bodyPart != "" {
		filter[dicomMetaBodyPart] = []string{bodyPart}
	}
	if modality != "" {
		filter[dicomMetaModality] = []string{modality}
	}
	return filter
}

// dicomDocsByMeta returns the live documents of one kind that have the given
// metadata, in order of key.
func (s *Server) dicomDocsByMeta(collection, kind string, meta map[string][]string) ([]storage.Doc, error) {
	docs, _, err := s.dicomSortedDocs(collection, kind, meta, "key", true, math.MaxInt)
	return docs, err
}

// dicomSortedDocs returns the first documents in the given order and how many
// match in all.
func (s *Server) dicomSortedDocs(collection, kind string, meta map[string][]string, sort string, asc bool, limit int) ([]storage.Doc, int, error) {
	filter := filterMetaAsFilter(meta)
	if filter == nil {
		filter = MetaFilter{}
	}
	filter[metaKind] = MetaCondition{In: []string{kind}, hasIn: true}
	page, total, err := s.searchDocuments(collection, filter, sort, asc, 0, limit)
	docs := make([]storage.Doc, len(page))
	for i := range page {
		docs[i] = page[i].Doc
	}
	return docs, total, err
}

// groupByParent sorts documents under the key of the document they belong to.
func groupByParent(docs []storage.Doc) map[string][]storage.Doc {
	groups := map[string][]storage.Doc{}
	for _, d := range docs {
		parent := first(d.Meta[metaParent])
		groups[parent] = append(groups[parent], d)
	}
	return groups
}

func dicomDocKeys(docs []storage.Doc) []string {
	keys := make([]string, len(docs))
	for i := range docs {
		keys[i] = docs[i].Key
	}
	return keys
}

// sortByStudyDate puts documents in order of date, then key; those without a
// date come first.
func sortByStudyDate(docs []storage.Doc) {
	slices.SortStableFunc(docs, func(a, b storage.Doc) int {
		return cmp.Or(
			strings.Compare(first(a.Meta[dicomMetaStudyDate]), first(b.Meta[dicomMetaStudyDate])),
			strings.Compare(a.Key, b.Key))
	})
}

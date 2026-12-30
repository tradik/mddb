package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"

	"mddb/internal/binlog"
	"mddb/internal/cache"
	"mddb/internal/storage"
	"mddb/internal/ttl"
	proto "mddb/proto"

	bolt "go.etcd.io/bbolt"
)

// BatchDeleter handles batch delete operations
type BatchDeleter struct {
	server     *Server
	maxWorkers int
}

// NewBatchDeleter creates a new batch deleter
func NewBatchDeleter(server *Server, maxWorkers int) *BatchDeleter {
	if maxWorkers <= 0 {
		maxWorkers = 8
	}
	return &BatchDeleter{
		server:     server,
		maxWorkers: maxWorkers,
	}
}

// DeletedDoc represents a document to delete
type DeletedDoc struct {
	Key     string
	Lang    string
	DocID   string
	Found   bool
	OldMeta map[string][]string
	Error   error
}

// ProcessBatchDelete processes multiple document deletions in parallel
func (bd *BatchDeleter) ProcessBatchDelete(ctx context.Context, collection string, deleteDocs []*proto.DeleteDocument) (*proto.DeleteBatchResponse, error) {
	if len(deleteDocs) == 0 {
		return &proto.DeleteBatchResponse{}, nil
	}

	// Phase 1: Parallel lookup
	deleted := bd.parallelLookup(ctx, collection, deleteDocs)

	// Phase 2: Single transaction delete
	resp := bd.commitDelete(collection, deleted)

	return resp, nil
}

// parallelLookup looks up documents in parallel
func (bd *BatchDeleter) parallelLookup(ctx context.Context, collection string, deleteDocs []*proto.DeleteDocument) []*DeletedDoc {
	deleted := make([]*DeletedDoc, len(deleteDocs))

	numWorkers := bd.maxWorkers
	if len(deleteDocs) < numWorkers {
		numWorkers = len(deleteDocs)
	}

	jobs := make(chan int, len(deleteDocs))
	var wg sync.WaitGroup

	// Start workers
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				deleted[idx] = bd.lookupDocument(collection, deleteDocs[idx])
			}
		}()
	}

	// Send jobs
	for i := range deleteDocs {
		jobs <- i
	}
	close(jobs)

	wg.Wait()
	return deleted
}

// lookupDocument looks up a document for deletion
func (bd *BatchDeleter) lookupDocument(collection string, deleteDoc *proto.DeleteDocument) *DeletedDoc {
	result := &DeletedDoc{
		Key:  deleteDoc.Key,
		Lang: deleteDoc.Lang,
	}

	// Validate
	if deleteDoc.Key == "" || deleteDoc.Lang == "" {
		result.Error = fmt.Errorf("missing key or lang")
		return result
	}

	// Generate ID
	docID := genID(collection, deleteDoc.Key, deleteDoc.Lang)
	result.DocID = docID

	// Load existing document (to get metadata for cleanup)
	err := bd.server.DBViewC(collection, func(tx *bolt.Tx) error {
		bDocs := tx.Bucket(bd.server.BucketNames.Docs)
		if v := bDocs.Get(storage.DocKey(collection, docID)); v != nil {
			existingDoc, err := unmarshalDoc(v)
			if err != nil {
				return err
			}
			result.Found = true
			result.OldMeta = existingDoc.Meta
		}
		return nil
	})

	if err != nil {
		result.Error = err
		return result
	}

	return result
}

// commitDelete commits all deletions in a single transaction
func (bd *BatchDeleter) commitDelete(collection string, deleted []*DeletedDoc) *proto.DeleteBatchResponse {
	resp := &proto.DeleteBatchResponse{}

	var bo binlog.BinlogOps
	// Single transaction for all deletions
	err := bd.server.DBUpdateC(collection, bo.InTx(bd.server.Binlog, func(tx *bolt.Tx) error {
		bDocs := tx.Bucket(bd.server.BucketNames.Docs)
		bIdx := tx.Bucket(bd.server.BucketNames.IdxMeta)
		bRev := tx.Bucket(bd.server.BucketNames.Rev)
		bByK := tx.Bucket(bd.server.BucketNames.ByKey)

		for _, d := range deleted {
			if d.Error != nil {
				resp.Failed++
				resp.Errors = append(resp.Errors, fmt.Sprintf("%s/%s: %v", d.Key, d.Lang, d.Error))
				continue
			}

			if !d.Found {
				resp.NotFound++
				continue
			}

			// Delete document and its TTL entry
			docKey := storage.DocKey(collection, d.DocID)
			if err := errors.Join(bDocs.Delete(docKey), ttl.SetTx(tx, &bo, collection, d.DocID, 0)); err != nil {
				resp.Failed++
				resp.Errors = append(resp.Errors, fmt.Sprintf("%s/%s: delete error: %v", d.Key, d.Lang, err))
				continue
			}
			bo.Delete("docs", docKey)

			// Delete the key-index entry: one per document, whatever spelling
			// the request uses (DOC-017).
			byKeyKey := storage.ByKeyKey(collection, d.Key, d.Lang)
			_ = bByK.Delete(byKeyKey)
			bo.Delete("bykey", byKeyKey)

			// Delete metadata indices
			if d.OldMeta != nil {
				for mk, vals := range d.OldMeta {
					for _, mv := range vals {
						metaKey := append(storage.MetaKeyPrefix(collection, mk, mv), []byte(d.DocID)...)
						_ = bIdx.Delete(metaKey)
						bo.Delete("idxmeta", metaKey)
					}
				}
			}

			// Delete revisions
			revPrefix := storage.RevPrefix(collection, d.DocID)
			c := bRev.Cursor()
			for k, _ := c.Seek(revPrefix); k != nil && bytes.HasPrefix(k, revPrefix); k, _ = c.Next() {
				_ = bRev.Delete(k)
				bo.Delete("rev", k)
			}

			// Invalidate cache
			cacheKey := cache.BuildCacheKey(collection, d.Key, d.Lang)
			bd.server.Cache.Delete(cacheKey)

			resp.Deleted++
		}

		return nil
	}))
	err = bo.Settle(bd.server.Binlog, err)

	if err != nil {
		resp.Failed++
		resp.Errors = append(resp.Errors, fmt.Sprintf("transaction error: %v", err))
	} else {
		// Once per batch rather than per document: the generation counter
		// makes one bump enough for the whole collection (GO-031).
		bd.server.invalidateSearchCache(collection)
	}

	return resp
}

package main

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"mddb/internal/binlog"
	"mddb/internal/storage"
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
	Key   string
	Lang  string
	DocID string
	Found bool
	Error error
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

	result.Error = bd.server.DBViewC(collection, func(tx *bolt.Tx) error {
		result.Found = tx.Bucket(bd.server.BucketNames.Docs).Get(storage.DocKey(collection, docID)) != nil
		return nil
	})
	return result
}

// commitDelete removes the documents in a single transaction, then cleans up
// after those it removed, as every other delete does.
func (bd *BatchDeleter) commitDelete(collection string, requested []*DeletedDoc) *proto.DeleteBatchResponse {
	resp := &proto.DeleteBatchResponse{}
	fail := func(format string, args ...any) {
		resp.Failed++
		resp.Errors = append(resp.Errors, fmt.Sprintf(format, args...))
	}

	var bo binlog.BinlogOps
	var removed []deletedDoc
	err := bd.server.DBUpdateC(collection, bo.InTx(bd.server.Binlog, func(tx *bolt.Tx) error {
		for _, d := range requested {
			if d.Error != nil {
				fail("%s/%s: %v", d.Key, d.Lang, d.Error)
				continue
			}
			if !d.Found {
				resp.NotFound++
				continue
			}
			ref := docRef{collection, d.Key, d.Lang, d.DocID}
			doc, err := bd.server.deleteDocTx(tx, &bo, ref, "")
			switch {
			case errors.Is(err, errDocNotFound): // named twice, or gone since the lookup
				resp.NotFound++
			case err != nil:
				fail("%s/%s: delete error: %v", d.Key, d.Lang, err)
			default:
				removed = append(removed, deletedDoc{ref, doc})
			}
		}
		return nil
	}))
	if err = bo.Settle(bd.server.Binlog, err); err != nil {
		fail("transaction error: %v", err)
		return resp
	}
	resp.Deleted = safeInt32(len(removed))
	bd.server.cleanUpDeleted(collection, removed)
	return resp
}

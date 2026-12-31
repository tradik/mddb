package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"mddb/internal/migrate"
	"mddb/internal/vector"
)

// Manual backup restore (SEC-015 / SEC-016).
//
// This is the single implementation behind POST /v1/restore and the gRPC
// Restore RPC. Both transports used to hand-roll the swap: HTTP closed the
// database outside the restore lock and, when the copy or reopen failed,
// left the server with a closed — or an already overwritten — database; gRPC
// copied the backup underneath the still-open handle, so the server kept
// serving the old data, reported success, and buried every later write at
// the next process restart.
//
// Contract: validate the backup BEFORE touching the live file, keep the live
// file as a snapshot until the swap is proven, and never return with s.DB in
// a state other than "open and serving" — on any failure the previous
// database comes back.

// restoreFromBackup replaces the live database with the backup at safeFrom
// (already validated by safeBackupPath) and rebuilds derived in-memory state.
//
// The backup is copied rather than moved: it belongs to whoever made it and
// must survive being restored from, twice if they like.
func (s *Server) restoreFromBackup(safeFrom string) error {
	// The swap drains every in-flight DBView/DBUpdate (GO-004) so no handler
	// observes a closed or half-swapped *bolt.DB.
	if err := s.withRestoreLock(func() error {
		// #336: the collection files come first; if the main file then fails
		// to swap, they are put back.
		undo, err := s.swapCollectionFiles(collectionDir(safeFrom))
		if err != nil {
			return err
		}
		if err := s.swapDatabase(safeFrom, func(dst string) error {
			return copyFile(safeFrom, dst)
		}); err != nil {
			undo()
			return err
		}
		_ = os.RemoveAll(collectionDir(s.Path) + ".pre-restore")
		return nil
	}); err != nil {
		return err
	}

	// Reset the binlog after a restore — followers must re-snapshot from the
	// restored state instead of applying their old LSN stream onto it.
	if s.Binlog != nil {
		if err := s.Binlog.Rotate(0); err != nil {
			slog.Warn("failed to reset binlog after restore", "err", err)
		}
	}
	return nil
}

// swapDatabase replaces the live database with the one at source.
//
// Contract (SEC-015 / SEC-016 / SEC-018): the source is proven openable before
// the live file is touched, the live file is kept as a rollback snapshot until
// the swap is proven, and this never returns with s.DB in a state other than
// "open and serving" — on any failure the previous database comes back.
//
// install puts the source database at dst. It is a parameter because the two
// callers differ only there: a restore copies, because the backup must survive;
// a replication snapshot is renamed, because it is a temp file the follower
// owns and copying a multi-gigabyte file it is about to delete is waste.
//
// MUST be called while holding the restore write lock.
func (s *Server) swapDatabase(source string, install func(dst string) error) error {
	// The source must be a database bolt can open at all — checked read-only,
	// before the live file is touched, so a truncated file or a half-received
	// stream can never destroy the current database.
	//
	// Opening it read-only is not enough: that skips the freelist walk every
	// real open performs, which is where a damaged page tree panics. A backup
	// copied while writes were landing passed that check, and the panic came
	// in reopen below — after the live file had been moved aside, past the
	// rollback, leaving the server with no open database (#266). The file is
	// proven by the full check, in a child process (see db_integrity.go).
	if err := verifyDatabase(source); err != nil {
		return fmt.Errorf("%s is not a usable database: %w", filepath.Base(source), err)
	}

	reopen := func() error {
		db, err := openBolt(s.Path, boltOptionsFor(s.Path))
		if err != nil {
			return err
		}
		// DOC-017: a backup or a snapshot from an older release is brought
		// to this build's schema before the server serves from it.
		if err := migrate.Run(db); err != nil {
			_ = db.Close()
			return err
		}
		s.DB = db
		s.rebuildInMemoryState()
		return nil
	}

	// Close first, then move the live file aside as the rollback snapshot.
	// Renaming (not copying) is atomic, costs no I/O on multi-gigabyte
	// databases, and only works reliably on a closed file — which is also the
	// only order Windows supports (WIN-002).
	_ = s.DB.Close()
	snapshot := s.Path + ".pre-restore"
	if err := os.Rename(s.Path, snapshot); err != nil {
		if roErr := reopen(); roErr != nil {
			return fmt.Errorf("pre-restore snapshot failed: %w (reopen also failed: %v)", err, roErr)
		}
		return fmt.Errorf("pre-restore snapshot failed (database untouched): %w", err)
	}

	rollback := func(cause error, stage string) error {
		// No os.Remove of s.Path first: os.Rename replaces an existing file on
		// every platform Go supports, Windows included, and removing it first
		// would open a window in which neither database is at s.Path.
		if rbErr := os.Rename(snapshot, s.Path); rbErr != nil {
			return fmt.Errorf("%s: %w (rollback rename failed: %v — database preserved at %s)", stage, cause, rbErr, snapshot)
		}
		if roErr := reopen(); roErr != nil {
			return fmt.Errorf("%s: %w (reopen after rollback failed: %v)", stage, cause, roErr)
		}
		return fmt.Errorf("%s (previous database restored): %w", stage, cause)
	}

	if err := install(s.Path); err != nil {
		return rollback(err, "installing the new database failed")
	}
	if err := reopen(); err != nil {
		return rollback(err, "new database failed to open")
	}

	_ = os.Remove(snapshot)
	return nil
}

// rebuildInMemoryState reloads all in-memory state from the new database.
// MUST be called while holding the restore write lock: it reads the freshly
// swapped s.DB and re-points the caches/managers. The managers and caches are
// reloaded IN PLACE (same pointers) so concurrent readers of
// Server.WebhookManager / SchemaManager / Cache never see a swapped field
// (GO-004). Shared by the replication snapshot path and manual restore.
func (s *Server) rebuildInMemoryState() {
	// Statistics of the old database (#349) must not outlive it.
	s.walks.reset()

	// Reload vector index. The store wraps the new DB; the in-memory index is
	// rebuilt asynchronously (loadVectorIndex acquires the restore read lock
	// via DBView, so it waits until this restore releases the write lock).
	if s.VectorIndex != nil && s.VectorStore != nil {
		s.VectorStore = vector.NewVectorStore(s.DB)
		s.VectorStore.SetRouter(s.router()) // #336
		// SRCH-023: the index checkpoints describe the database that was
		// just replaced; the reload must not find them.
		s.invalidateCheckpoints()
		go s.loadVectorIndex()
	}

	s.reloadFTSManagers()
	s.reloadDataManagers()
	if s.SpellManager != nil {
		s.SpellManager.LoadAll()
	}

	// Reload webhooks in place.
	if s.WebhookManager != nil {
		if err := s.WebhookManager.Reload(s.DB); err != nil {
			slog.Warn("webhook reload after restore failed", "err", err)
		}
	}

	// Reload schemas in place.
	if s.SchemaManager != nil {
		if err := s.SchemaManager.Reload(s.DB); err != nil {
			slog.Warn("schema reload after restore failed", "err", err)
		}
	}

	s.clearReadCaches()
	dicomVolumes.forget("")

	slog.Info("in-memory state rebuilt after database swap")
}

// reloadFTSManagers re-points FTS and its managers at the new handle; their
// in-memory caches are rebuilt from it. Before SEC-015/016 these kept the
// closed handle after a snapshot restore, so every search errored until
// restart.
func (s *Server) reloadFTSManagers() {
	if s.FTSIndex != nil {
		s.FTSIndex.Reload(s.DB)
	}
	if s.SynonymManager != nil {
		if err := s.SynonymManager.Reload(s.DB); err != nil {
			slog.Warn("synonym reload after restore failed", "err", err)
		}
	}
	if s.StopWordManager != nil {
		if err := s.StopWordManager.Reload(s.DB); err != nil {
			slog.Warn("stopword reload after restore failed", "err", err)
		}
	}
}

// reloadDataManagers reloads the managers of the server's own data. They
// follow s.DB (FollowDB), so they already write to the new file; their
// in-memory state is reloaded from it here. Before 2.18.3 they kept the
// closed handle, and every write to users, keys, automations, configs or
// curation rules failed until a restart.
func (s *Server) reloadDataManagers() {
	for name, reload := range map[string]func() error{
		"collection configs": func() error { return reloadIf(s.CollectionManager != nil, s.CollectionManager.LoadAll) },
		"aliases":            func() error { return reloadIf(s.Aliases != nil, s.Aliases.LoadAll) },
		"auth":               func() error { return reloadIf(s.AuthManager != nil, s.AuthManager.LoadAll) },
		"automations":        func() error { return reloadIf(s.AutomationManager != nil, s.AutomationManager.LoadAll) },
		"curation rules":     func() error { return reloadIf(s.CurationManager != nil, s.CurationManager.LoadAll) },
		"tenant configs":     func() error { return reloadIf(s.Tenants != nil, s.Tenants.LoadAll) }, // GO-054
	} {
		if err := reload(); err != nil {
			slog.Warn("reload after restore failed", "what", name, "err", err)
		}
	}
}

// clearReadCaches drops every read cache in place — same objects (and their
// cleanup goroutines), contents cleared. A cache that outlives its database
// is how GO-002 happened; one that outlives a corpus pack install or removal
// (AGT-005) answers from before it.
func (s *Server) clearReadCaches() {
	if s.Cache != nil {
		s.Cache.Clear()
	}
	if s.LockFreeCache != nil {
		s.LockFreeCache.Clear()
	}
	s.SearchCache.Clear()
}

// reloadIf calls load when ok, for managers that may not exist.
func reloadIf(ok bool, load func() error) error {
	if !ok {
		return nil
	}
	return load()
}

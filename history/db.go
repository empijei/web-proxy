package history

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "modernc.org/sqlite" // Register the pure-Go SQLite database/sql driver.
)

const sqliteBusyTimeoutMS = 5000

func isFileDSN(dsn string) bool {
	return dsn != "" && dsn != ":memory:" && !strings.HasPrefix(dsn, "file:")
}

func tightenFilePerms(path string) {
	if err := os.Chmod(path, 0o600); err != nil && !os.IsNotExist(err) {
		return
	}
}

// OpenDB opens a SQLite database at dsn (a file path or ":memory:") and configures
// connection settings and pragmas suitable for concurrent proxy recording.
func OpenDB(ctx context.Context, dsn string) (*sql.DB, error) {
	if isFileDSN(dsn) {
		// Pre-create with 0o600 so captured traffic/credentials are never world-readable.
		if f, err := os.OpenFile(dsn, os.O_CREATE|os.O_RDWR, 0o600); err == nil { //nolint:gosec // Operator-configured DB path.
			_ = f.Close()
			tightenFilePerms(dsn)
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", dsn, err)
	}

	// SQLite only supports one writer at a time, and ":memory:" databases are
	// per-connection. Keeping a single pooled connection prevents SQLITE_BUSY
	// errors under concurrent proxy traffic and keeps ":memory:" consistent.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		fmt.Sprintf("PRAGMA busy_timeout = %d;", sqliteBusyTimeoutMS),
		"PRAGMA foreign_keys = ON;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, pragma := range pragmas {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %q: %w", pragma, err)
		}
	}
	if isFileDSN(dsn) {
		tightenFilePerms(dsn)
		tightenFilePerms(dsn + "-wal")
		tightenFilePerms(dsn + "-shm")
	}

	return db, nil
}

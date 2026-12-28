package history

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // Register the pure-Go SQLite database/sql driver.
)

const sqliteBusyTimeoutMS = 5000

// OpenDB opens a SQLite database at dsn (a file path or ":memory:") and configures
// connection settings and pragmas suitable for concurrent proxy recording.
func OpenDB(ctx context.Context, dsn string) (*sql.DB, error) {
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

	return db, nil
}

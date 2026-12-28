// Package historydb contains sqlc-generated queries and schema for proxy history storage.
package historydb

import _ "embed"

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate -f ../../../sqlc.yaml

// Schema contains the SQLite DDL statements for the history database.
//
//go:embed schema.sql
var Schema string

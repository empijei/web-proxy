// Package scopedb contains sqlc-generated queries and schema for target scope storage.
package scopedb

import _ "embed"

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate -f ../../../sqlc.yaml

// Schema contains the SQLite DDL statements for the scope tables.
//
//go:embed schema.sql
var Schema string

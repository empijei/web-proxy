// Package rewritedb contains sqlc-generated queries and schema for Match & Replace rules.
package rewritedb

import _ "embed"

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate -f ../../../sqlc.yaml

// Schema contains the SQLite DDL statements for rewrite rules.
//
//go:embed schema.sql
var Schema string

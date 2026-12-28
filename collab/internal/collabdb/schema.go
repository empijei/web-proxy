// Package collabdb contains sqlc-generated queries and schema for annotations and findings.
package collabdb

import _ "embed"

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate -f ../../../sqlc.yaml

// Schema contains the SQLite DDL statements for annotations and findings.
//
//go:embed schema.sql
var Schema string

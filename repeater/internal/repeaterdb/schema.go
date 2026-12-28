// Package repeaterdb contains sqlc-generated queries and schema for Repeater tabs and send history.
package repeaterdb

import _ "embed"

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate -f ../../../sqlc.yaml

// Schema contains the SQLite DDL statements for the Repeater tables.
//
//go:embed schema.sql
var Schema string

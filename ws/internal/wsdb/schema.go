// Package wsdb provides sqlc-generated SQLite persistence for WebSocket frames.
package wsdb

import _ "embed"

// Schema contains the SQLite DDL for the ws_messages table.
//
//go:embed schema.sql
var Schema string

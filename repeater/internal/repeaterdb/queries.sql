-- name: ListTabs :many
SELECT
    id,
    name,
    scheme,
    host,
    port,
    raw_request,
    source_round_trip_id,
    created_at
FROM repeater_tabs
ORDER BY id ASC;

-- name: GetTab :one
SELECT
    id,
    name,
    scheme,
    host,
    port,
    raw_request,
    source_round_trip_id,
    created_at
FROM repeater_tabs
WHERE id = ?;

-- name: InsertTab :one
INSERT INTO repeater_tabs (
    name,
    scheme,
    host,
    port,
    raw_request,
    source_round_trip_id,
    created_at
) VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id, name, scheme, host, port, raw_request, source_round_trip_id, created_at;

-- name: UpdateTab :one
UPDATE repeater_tabs
SET name = ?,
    scheme = ?,
    host = ?,
    port = ?,
    raw_request = ?
WHERE id = ?
RETURNING id, name, scheme, host, port, raw_request, source_round_trip_id, created_at;

-- name: DeleteTabHistory :exec
DELETE FROM repeater_history
WHERE tab_id = ?;

-- name: DeleteTab :exec
DELETE FROM repeater_tabs
WHERE id = ?;

-- name: InsertExchange :one
INSERT INTO repeater_history (
    tab_id,
    scheme,
    host,
    port,
    raw_request,
    raw_response,
    status_code,
    duration_ms,
    response_bytes,
    history_round_trip_id,
    sent_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, tab_id, scheme, host, port, raw_request, raw_response, status_code, duration_ms, response_bytes, history_round_trip_id, sent_at;

-- name: ListTabHistory :many
SELECT
    id,
    tab_id,
    scheme,
    host,
    port,
    raw_request,
    raw_response,
    status_code,
    duration_ms,
    response_bytes,
    history_round_trip_id,
    sent_at
FROM repeater_history
WHERE tab_id = ?
ORDER BY id ASC;

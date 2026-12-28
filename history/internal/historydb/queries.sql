-- name: InsertRequest :exec
INSERT INTO history_entries (
    id,
    scheme,
    host,
    method,
    path_and_query,
    started_at,
    proxy_name,
    original_request
) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateEditedRequest :exec
UPDATE history_entries
SET request_edited = TRUE,
    edited_request = ?
WHERE id = ?;

-- name: UpdateResponse :exec
UPDATE history_entries
SET status_code = ?,
    content_type = ?,
    original_response = ?
WHERE id = ?;

-- name: UpdateEditedResponse :exec
UPDATE history_entries
SET response_edited = TRUE,
    edited_response = ?
WHERE id = ?;

-- name: GetEntry :one
SELECT
    id,
    scheme,
    host,
    method,
    path_and_query,
    status_code,
    content_type,
    started_at,
    proxy_name,
    request_edited,
    response_edited,
    original_request,
    edited_request,
    original_response,
    edited_response
FROM history_entries
WHERE id = ?;

-- name: ListEntries :many
SELECT
    id,
    scheme,
    host,
    method,
    path_and_query,
    status_code,
    content_type,
    started_at,
    proxy_name,
    request_edited,
    response_edited,
    original_request,
    edited_request,
    original_response,
    edited_response
FROM history_entries
ORDER BY id ASC;

-- name: ListEntriesRange :many
SELECT
    id,
    scheme,
    host,
    method,
    path_and_query,
    status_code,
    content_type,
    started_at,
    proxy_name,
    request_edited,
    response_edited,
    original_request,
    edited_request,
    original_response,
    edited_response
FROM history_entries
WHERE id > sqlc.arg(after_id) AND id < sqlc.arg(until_id)
ORDER BY id ASC
LIMIT sqlc.arg(page_size);

-- name: GetMaxID :one
SELECT CAST(COALESCE(MAX(id), 0) AS INTEGER) AS max_id
FROM history_entries;

-- name: ListEntryMetadata :many
SELECT
    id,
    scheme,
    host,
    method,
    path_and_query,
    status_code,
    content_type,
    started_at,
    proxy_name,
    request_edited,
    response_edited
FROM history_entries
ORDER BY id ASC;

-- name: SearchMetadata :many
SELECT
    id,
    scheme,
    host,
    method,
    path_and_query,
    status_code,
    content_type,
    started_at,
    proxy_name,
    request_edited,
    response_edited
FROM history_entries
WHERE id > sqlc.arg(after_id)
  AND (CAST(sqlc.arg(host) AS TEXT) = '' OR INSTR(LOWER(host), LOWER(CAST(sqlc.arg(host) AS TEXT))) > 0)
  AND (CAST(sqlc.arg(method) AS TEXT) = '' OR UPPER(method) = UPPER(CAST(sqlc.arg(method) AS TEXT)))
  AND (CAST(sqlc.arg(status_min) AS INTEGER) <= 0 OR status_code >= CAST(sqlc.arg(status_min) AS INTEGER))
  AND (CAST(sqlc.arg(status_max) AS INTEGER) <= 0 OR status_code <= CAST(sqlc.arg(status_max) AS INTEGER))
  AND (CAST(sqlc.arg(content_type) AS TEXT) = '' OR INSTR(LOWER(content_type), LOWER(CAST(sqlc.arg(content_type) AS TEXT))) > 0)
  AND (
      CAST(sqlc.arg(query) AS TEXT) = ''
      OR INSTR(LOWER(host), LOWER(CAST(sqlc.arg(query) AS TEXT))) > 0
      OR INSTR(LOWER(path_and_query), LOWER(CAST(sqlc.arg(query) AS TEXT))) > 0
      OR INSTR(LOWER(original_request), LOWER(CAST(sqlc.arg(query) AS TEXT))) > 0
      OR INSTR(LOWER(edited_request), LOWER(CAST(sqlc.arg(query) AS TEXT))) > 0
      OR INSTR(LOWER(original_response), LOWER(CAST(sqlc.arg(query) AS TEXT))) > 0
      OR INSTR(LOWER(edited_response), LOWER(CAST(sqlc.arg(query) AS TEXT))) > 0
  )
ORDER BY id ASC
LIMIT sqlc.arg(page_size);

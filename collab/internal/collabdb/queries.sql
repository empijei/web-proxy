-- name: ListAnnotations :many
SELECT
    round_trip_id,
    tags_json,
    note,
    color,
    author,
    updated_at
FROM history_annotations
ORDER BY round_trip_id ASC;

-- name: GetAnnotation :one
SELECT
    round_trip_id,
    tags_json,
    note,
    color,
    author,
    updated_at
FROM history_annotations
WHERE round_trip_id = ?;

-- name: UpsertAnnotation :one
INSERT INTO history_annotations (
    round_trip_id,
    tags_json,
    note,
    color,
    author,
    updated_at
) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(round_trip_id) DO UPDATE SET
    tags_json = excluded.tags_json,
    note = excluded.note,
    color = excluded.color,
    author = excluded.author,
    updated_at = excluded.updated_at
RETURNING round_trip_id, tags_json, note, color, author, updated_at;

-- name: DeleteAnnotation :exec
DELETE FROM history_annotations
WHERE round_trip_id = ?;

-- name: ListFindings :many
SELECT
    id,
    title,
    severity,
    status,
    summary,
    evidence_ids_json,
    repro_request,
    author,
    created_at,
    updated_at
FROM findings
ORDER BY id DESC;

-- name: GetFinding :one
SELECT
    id,
    title,
    severity,
    status,
    summary,
    evidence_ids_json,
    repro_request,
    author,
    created_at,
    updated_at
FROM findings
WHERE id = ?;

-- name: InsertFinding :one
INSERT INTO findings (
    title,
    severity,
    status,
    summary,
    evidence_ids_json,
    repro_request,
    author,
    created_at,
    updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, title, severity, status, summary, evidence_ids_json, repro_request, author, created_at, updated_at;

-- name: UpdateFinding :one
UPDATE findings
SET title = ?,
    severity = ?,
    status = ?,
    summary = ?,
    evidence_ids_json = ?,
    repro_request = ?,
    updated_at = ?
WHERE id = ?
RETURNING id, title, severity, status, summary, evidence_ids_json, repro_request, author, created_at, updated_at;

-- name: DeleteFinding :exec
DELETE FROM findings
WHERE id = ?;

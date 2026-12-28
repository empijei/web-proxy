-- name: InsertWSMessage :one
INSERT INTO ws_messages (
    stream_id, host, path, direction, opcode, payload, payload_size, is_binary, timestamp
) VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?, ?
)
RETURNING *;

-- name: ListWSMessages :many
SELECT * FROM ws_messages
WHERE (? = '' OR INSTR(LOWER(host), LOWER(?)) > 0)
ORDER BY id ASC
LIMIT ?;

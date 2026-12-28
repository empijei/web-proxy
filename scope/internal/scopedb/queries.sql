-- name: ListScopeRules :many
SELECT
    id,
    enabled,
    exclude,
    scheme,
    host_pattern,
    path_prefix
FROM scope_rules
ORDER BY id ASC;

-- name: InsertScopeRule :one
INSERT INTO scope_rules (
    enabled,
    exclude,
    scheme,
    host_pattern,
    path_prefix
) VALUES (?, ?, ?, ?, ?)
RETURNING id, enabled, exclude, scheme, host_pattern, path_prefix;

-- name: DeleteScopeRule :exec
DELETE FROM scope_rules
WHERE id = ?;

-- name: SetScopeRuleEnabled :exec
UPDATE scope_rules
SET enabled = ?
WHERE id = ?;

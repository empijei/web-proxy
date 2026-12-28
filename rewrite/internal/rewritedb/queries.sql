-- name: ListRewriteRules :many
SELECT
    id,
    enabled,
    phase,
    target,
    is_regex,
    match_pattern,
    replacement,
    comment
FROM rewrite_rules
ORDER BY id ASC;

-- name: InsertRewriteRule :one
INSERT INTO rewrite_rules (
    enabled,
    phase,
    target,
    is_regex,
    match_pattern,
    replacement,
    comment
) VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id, enabled, phase, target, is_regex, match_pattern, replacement, comment;

-- name: SetRewriteRuleEnabled :exec
UPDATE rewrite_rules
SET enabled = ?
WHERE id = ?;

-- name: DeleteRewriteRule :exec
DELETE FROM rewrite_rules
WHERE id = ?;

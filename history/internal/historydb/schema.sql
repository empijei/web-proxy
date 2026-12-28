CREATE TABLE IF NOT EXISTS history_entries (
    id INTEGER PRIMARY KEY,
    scheme TEXT NOT NULL DEFAULT '',
    host TEXT NOT NULL DEFAULT '',
    method TEXT NOT NULL DEFAULT '',
    path_and_query TEXT NOT NULL DEFAULT '',
    status_code INTEGER NOT NULL DEFAULT 0,
    content_type TEXT NOT NULL DEFAULT '',
    started_at DATETIME NOT NULL,
    proxy_name TEXT NOT NULL DEFAULT '',
    request_edited BOOLEAN NOT NULL DEFAULT FALSE,
    response_edited BOOLEAN NOT NULL DEFAULT FALSE,
    original_request TEXT NOT NULL DEFAULT '',
    edited_request TEXT NOT NULL DEFAULT '',
    original_response TEXT NOT NULL DEFAULT '',
    edited_response TEXT NOT NULL DEFAULT ''
);

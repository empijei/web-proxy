CREATE TABLE IF NOT EXISTS history_annotations (
    round_trip_id INTEGER PRIMARY KEY,
    tags_json TEXT NOT NULL DEFAULT '[]',
    note TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT 'human',
    updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS findings (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    severity TEXT NOT NULL DEFAULT 'info',
    status TEXT NOT NULL DEFAULT 'open',
    summary TEXT NOT NULL DEFAULT '',
    evidence_ids_json TEXT NOT NULL DEFAULT '[]',
    repro_request TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT 'human',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS ws_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    stream_id TEXT NOT NULL,
    host TEXT NOT NULL,
    path TEXT NOT NULL,
    direction TEXT NOT NULL,
    opcode TEXT NOT NULL,
    payload TEXT NOT NULL,
    payload_size INTEGER NOT NULL,
    is_binary BOOLEAN NOT NULL,
    timestamp DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ws_messages_host ON ws_messages(host);

-- Initial schema for Pantheon Core.
--
-- User source code never lives here. The database stores identity, metadata and
-- history; the filesystem stores projects. See ADR-006.

CREATE TABLE challenges (
    id             TEXT PRIMARY KEY,
    title          TEXT NOT NULL,
    subtitle       TEXT NOT NULL DEFAULT '',
    description    TEXT NOT NULL DEFAULT '',
    category       TEXT NOT NULL,
    difficulty     TEXT NOT NULL,
    estimated_time INTEGER,
    tags           TEXT NOT NULL DEFAULT '[]',
    authors        TEXT NOT NULL DEFAULT '[]',
    license        TEXT NOT NULL DEFAULT '',
    updated_at     TEXT NOT NULL
);

CREATE TABLE challenge_versions (
    challenge_id   TEXT NOT NULL REFERENCES challenges(id) ON DELETE CASCADE,
    version        TEXT NOT NULL,
    spec_version   TEXT NOT NULL,
    languages      TEXT NOT NULL DEFAULT '[]',
    package_url    TEXT NOT NULL DEFAULT '',
    package_sha256 TEXT NOT NULL DEFAULT '',
    package_size   INTEGER NOT NULL DEFAULT 0,
    cached_path    TEXT NOT NULL DEFAULT '',
    installed_at   TEXT,
    PRIMARY KEY (challenge_id, version)
);

CREATE INDEX idx_challenge_versions_installed
    ON challenge_versions (challenge_id, installed_at);

CREATE TABLE workspaces (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    challenge_id      TEXT NOT NULL,
    challenge_version TEXT NOT NULL,
    language          TEXT NOT NULL,
    path              TEXT NOT NULL UNIQUE,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    last_opened_at    TEXT
);

CREATE INDEX idx_workspaces_challenge ON workspaces (challenge_id);

CREATE TABLE progress (
    workspace_id INTEGER PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    state        TEXT NOT NULL DEFAULT 'created',
    completed_at TEXT,
    updated_at   TEXT NOT NULL
);

CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER REFERENCES workspaces(id) ON DELETE SET NULL,
    kind         TEXT NOT NULL,
    started_at   TEXT NOT NULL,
    ended_at     TEXT
);

CREATE INDEX idx_sessions_started ON sessions (started_at);

-- attempts.verdict holds the runner verdict. tests_passed/tests_failed are NULL
-- when the runner could not attribute individual results; NULL means unknown and
-- must never be rendered as zero. See ADR-009.
CREATE TABLE attempts (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    started_at   TEXT NOT NULL,
    duration_ms  INTEGER NOT NULL DEFAULT 0,
    verdict      TEXT NOT NULL,
    exit_code    INTEGER NOT NULL DEFAULT 0,
    tests_passed INTEGER,
    tests_failed INTEGER,
    log_path     TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_attempts_workspace ON attempts (workspace_id, started_at);

CREATE TABLE preferences (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

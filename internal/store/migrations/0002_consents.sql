-- Consent to execute a challenge's code, per immutable content version (ADR-014).
--
-- Keyed by (challenge_id, version) rather than by workspace: the same content in
-- two workspaces is the same code, and a new version is new bytes that must be
-- accepted again. Rows are never deleted, so the table is also the record of what
-- this machine agreed to run and when.

CREATE TABLE consents (
    challenge_id TEXT NOT NULL,
    version      TEXT NOT NULL,
    accepted_at  TEXT NOT NULL,
    PRIMARY KEY (challenge_id, version)
);

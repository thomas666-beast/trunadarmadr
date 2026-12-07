CREATE TABLE node_keys (
    id          BIGSERIAL PRIMARY KEY,
    sign_pub    BYTEA NOT NULL,
    sign_priv   BYTEA NOT NULL,   -- encrypted with TRUNA_KEY_PASSPHRASE
    enc_pub     BYTEA NOT NULL,
    enc_priv    BYTEA NOT NULL,   -- encrypted with TRUNA_KEY_PASSPHRASE
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX node_keys_one_active ON node_keys (is_active) WHERE is_active;

CREATE TABLE peers (
    id             BIGSERIAL PRIMARY KEY,
    hostname       TEXT NOT NULL UNIQUE,
    state          TEXT NOT NULL CHECK (state IN
                   ('outgoing_pending','incoming_pending','active','rejected','revoked')),
    peer_sign_pub  BYTEA,
    peer_enc_pub   BYTEA,
    fingerprint    TEXT,
    record_json    JSONB,
    record_hash    BYTEA,
    local_sig      BYTEA,
    peer_sig       BYTEA,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id          BIGSERIAL PRIMARY KEY,
    username    TEXT NOT NULL UNIQUE,
    pass_hash   TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user','admin')),
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE messages (
    id          UUID PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder      TEXT NOT NULL CHECK (folder IN ('inbox','sent','drafts','trash')),
    peer_id     BIGINT REFERENCES peers(id),
    from_addr   TEXT NOT NULL,
    to_addr     TEXT NOT NULL,
    subject     TEXT NOT NULL DEFAULT '',
    body        TEXT NOT NULL DEFAULT '',
    is_read     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX messages_user_folder ON messages (user_id, folder, created_at DESC);

CREATE TABLE outbox (
    id          UUID PRIMARY KEY,
    message_id  UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    peer_id     BIGINT NOT NULL REFERENCES peers(id),
    status      TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','sent','failed')),
    attempts    INT NOT NULL DEFAULT 0,
    last_error  TEXT,
    next_try    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX outbox_due ON outbox (status, next_try);

CREATE TABLE audit_log (
    id      BIGSERIAL PRIMARY KEY,
    at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor   TEXT NOT NULL,
    action  TEXT NOT NULL,
    peer    TEXT,
    detail  TEXT
);
CREATE INDEX audit_log_at ON audit_log (at DESC);

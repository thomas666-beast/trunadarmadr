CREATE TABLE inbound_seen (
    peer_id     BIGINT NOT NULL REFERENCES peers(id) ON DELETE CASCADE,
    message_id  TEXT NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (peer_id, message_id)
);
CREATE INDEX inbound_seen_recent ON inbound_seen (peer_id, received_at DESC);

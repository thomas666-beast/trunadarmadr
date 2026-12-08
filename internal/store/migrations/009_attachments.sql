CREATE TABLE message_attachments (
    id           UUID PRIMARY KEY,
    message_id   UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    position     INT NOT NULL,
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size         INT NOT NULL CHECK (size >= 0),
    data         BYTEA NOT NULL
);
CREATE INDEX message_attachments_msg ON message_attachments (message_id, position);

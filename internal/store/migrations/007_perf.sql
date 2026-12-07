-- delivery status lookups and ON DELETE CASCADE from messages
CREATE INDEX outbox_message ON outbox (message_id);

-- audit filter by peer
CREATE INDEX audit_log_peer ON audit_log (peer, at DESC);

-- replay-table purge and "received in the last hour" stats
CREATE INDEX inbound_seen_received ON inbound_seen (received_at);

-- unread badge counts
CREATE INDEX messages_unread ON messages (user_id, folder) WHERE NOT is_read;

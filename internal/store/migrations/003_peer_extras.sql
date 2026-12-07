ALTER TABLE peers ADD COLUMN role TEXT CHECK (role IN ('initiator','responder'));
ALTER TABLE peers ADD COLUMN expected_fingerprint TEXT;
CREATE INDEX peers_record_hash ON peers (record_hash);

ALTER TABLE peers ADD COLUMN quota_per_hour INT
    CHECK (quota_per_hour IS NULL OR quota_per_hour > 0);
CREATE INDEX audit_log_action ON audit_log (action, at DESC);

ALTER TABLE peers DROP CONSTRAINT peers_state_check;
ALTER TABLE peers ADD CONSTRAINT peers_state_check CHECK (state IN
  ('outgoing_pending','incoming_pending','awaiting_confirm','active','rejected','revoked'));

-- Additional indexes for account ownership lookups, bans, and invite cascades.
CREATE INDEX IF NOT EXISTS rooms_owner_identity_idx ON rooms(owner_identity_id);
CREATE INDEX IF NOT EXISTS room_bans_account_idx ON room_bans(account_id);
CREATE INDEX IF NOT EXISTS room_invites_account_idx ON room_invites(account_id);

-- Preserve initial start offset on currently playing media for queue loop.
ALTER TABLE playback_states ADD COLUMN start_seconds REAL NOT NULL DEFAULT 0 CHECK(start_seconds >= 0);


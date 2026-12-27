-- Performance indexes for maintenance cleanup, room discovery/library lookups, and admin reports.
CREATE INDEX IF NOT EXISTS room_events_created_at_idx ON room_events(created_at);
CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON sessions(expires_at);
CREATE INDEX IF NOT EXISTS rooms_active_cleanup_idx ON rooms(deleted_at, last_active_at);
CREATE INDEX IF NOT EXISTS room_members_identity_idx ON room_members(identity_id);
CREATE INDEX IF NOT EXISTS room_queue_items_media_idx ON room_queue_items(media_id);
CREATE INDEX IF NOT EXISTS playback_states_media_idx ON playback_states(current_media_id);
CREATE INDEX IF NOT EXISTS room_reports_resolved_created_idx ON room_reports(resolved_at, created_at DESC);

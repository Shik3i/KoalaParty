package app

import (
	"context"
	"time"
)

func (a *application) maintenanceLoop(ctx context.Context) {
	a.runMaintenance(ctx)
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.runMaintenance(ctx)
		}
	}
}
func (a *application) runMaintenance(ctx context.Context) {
	logErr := func(op string, err error) {
		if err != nil && a.logger != nil {
			a.logger.Warn("maintenance failed", "op", op, "error", err.Error())
		}
	}
	cutoff := time.Now().Add(-a.getActivityMaxAge()).UTC().Format("2006-01-02 15:04:05")
	_, err := a.db.ExecContext(ctx, "DELETE FROM room_events WHERE created_at < ?", cutoff)
	logErr("prune_old_events", err)
	_, err = a.db.ExecContext(ctx, `DELETE FROM room_events WHERE id IN (SELECT id FROM (SELECT id,row_number() OVER(PARTITION BY room_id ORDER BY created_at DESC, rowid DESC) n FROM room_events) WHERE n>?)`, a.getActivityMaxEvents())
	logErr("prune_excess_events", err)
	_, err = a.db.ExecContext(ctx, "DELETE FROM command_receipts WHERE created_at < datetime('now', '-24 hours')")
	logErr("prune_receipts", err)
	roomCutoff := time.Now().Add(-a.getRoomMaxIdle()).UTC().Format("2006-01-02 15:04:05")
	rows, e := a.db.QueryContext(ctx, "SELECT id FROM rooms WHERE deleted_at IS NULL AND last_active_at < ?", roomCutoff)
	if e != nil {
		logErr("query_idle_rooms", e)
	} else {
		var ids []string
		for rows.Next() {
			var id string
			if scanErr := rows.Scan(&id); scanErr == nil && id != "" {
				ids = append(ids, id)
			}
		}
		logErr("iterate_idle_rooms", rows.Err())
		rows.Close()
		for _, id := range ids {
			if !a.hub.activeRoom(id) {
				_, err = a.db.ExecContext(ctx, "UPDATE rooms SET deleted_at=CURRENT_TIMESTAMP WHERE id=? AND deleted_at IS NULL AND last_active_at < ?", id, roomCutoff)
				logErr("soft_delete_idle_room", err)
			}
		}
	}
	_, err = a.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at < CURRENT_TIMESTAMP")
	logErr("prune_sessions", err)
}

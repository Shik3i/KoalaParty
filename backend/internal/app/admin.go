package app

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (a *application) adminStats(w http.ResponseWriter, r *http.Request, p principal) {
	var totalAccounts int
	if err := a.db.QueryRow("SELECT count(*) FROM accounts").Scan(&totalAccounts); err != nil {
		if a.logger != nil {
			a.logger.Warn("admin stats accounts query failed", "error", err.Error())
		}
		problem(w, 500, "database_error", "Could not load statistics.")
		return
	}

	var totalRooms int
	if err := a.db.QueryRow("SELECT count(*) FROM rooms WHERE deleted_at IS NULL").Scan(&totalRooms); err != nil {
		if a.logger != nil {
			a.logger.Warn("admin stats rooms query failed", "error", err.Error())
		}
		problem(w, 500, "database_error", "Could not load statistics.")
		return
	}

	onlineUsers := a.hub.onlineCount()

	a.hub.mu.RLock()
	activeRoomCounts := make(map[string]int, len(a.hub.rooms))
	for rid, clients := range a.hub.rooms {
		unique := make(map[string]struct{})
		for c := range clients {
			unique[c.identity] = struct{}{}
		}
		activeRoomCounts[rid] = len(unique)
	}
	a.hub.mu.RUnlock()

	titles := make(map[string]string, len(activeRoomCounts))
	if len(activeRoomCounts) > 0 {
		placeholders := make([]string, 0, len(activeRoomCounts))
		args := make([]any, 0, len(activeRoomCounts))
		for rid := range activeRoomCounts {
			placeholders = append(placeholders, "?")
			args = append(args, rid)
		}
		rows, err := a.db.Query("SELECT p.room_id, coalesce(m.title,'') FROM playback_states p JOIN media_items m ON m.id=p.current_media_id WHERE p.room_id IN ("+strings.Join(placeholders, ",")+")", args...)
		if err != nil {
			if a.logger != nil {
				a.logger.Warn("admin stats titles query failed", "error", err.Error())
			}
		} else {
			for rows.Next() {
				var rid, title string
				if scanErr := rows.Scan(&rid, &title); scanErr == nil {
					titles[rid] = title
				}
			}
			if rowErr := rows.Err(); rowErr != nil && a.logger != nil {
				a.logger.Warn("admin stats titles rows failed", "error", rowErr.Error())
			}
			rows.Close()
		}
	}
	activeRoomsList := make([]map[string]any, 0, len(activeRoomCounts))
	for rid, viewerCount := range activeRoomCounts {
		activeRoomsList = append(activeRoomsList, map[string]any{
			"roomId":       rid,
			"label":        roomLabel(rid),
			"viewerCount":  viewerCount,
			"currentVideo": titles[rid],
		})
	}
	writeJSON(w, 200, map[string]any{
		"totalAccounts": totalAccounts,
		"totalRooms":    totalRooms,
		"onlineUsers":   onlineUsers,
		"activeRooms":   activeRoomsList,
	})
}

func (a *application) adminSettings(w http.ResponseWriter, r *http.Request, p principal) {
	if r.Method == "GET" {
		a.mu.RLock()
		defer a.mu.RUnlock()
		environmentOverrides := make([]string, 0, len(a.settingOverrides))
		for key, enabled := range a.settingOverrides {
			if enabled {
				environmentOverrides = append(environmentOverrides, key)
			}
		}
		sort.Strings(environmentOverrides)
		writeJSON(w, 200, map[string]any{
			"sessionTTL":           a.sessionTTL.String(),
			"activityMaxAge":       a.activityMaxAge.String(),
			"activityMaxEvents":    a.activityMaxEvents,
			"roomMaxIdle":          a.roomMaxIdle.String(),
			"publicRooms":          a.publicRooms,
			"environmentOverrides": environmentOverrides,
		})
		return
	}
	a.settingsUpdateMu.Lock()
	defer a.settingsUpdateMu.Unlock()

	var in struct {
		SessionTTL        string `json:"sessionTTL"`
		ActivityMaxAge    string `json:"activityMaxAge"`
		ActivityMaxEvents int    `json:"activityMaxEvents"`
		RoomMaxIdle       string `json:"roomMaxIdle"`
		PublicRooms       bool   `json:"publicRooms"`
	}
	if !decode(w, r, &in) {
		return
	}

	sessionTTL, err := time.ParseDuration(in.SessionTTL)
	if err != nil || sessionTTL < 5*time.Minute || sessionTTL > 365*24*time.Hour {
		problem(w, 400, "invalid_settings", "Session TTL must be between 5m and 8760h.")
		return
	}
	activityMaxAge, err := time.ParseDuration(in.ActivityMaxAge)
	if err != nil || activityMaxAge < time.Hour || activityMaxAge > 3650*24*time.Hour {
		problem(w, 400, "invalid_settings", "Activity Max Age must be between 1h and 87600h.")
		return
	}
	roomMaxIdle, err := time.ParseDuration(in.RoomMaxIdle)
	if err != nil || roomMaxIdle < time.Hour || roomMaxIdle > 3650*24*time.Hour {
		problem(w, 400, "invalid_settings", "Room Max Idle must be between 1h and 87600h.")
		return
	}
	if in.ActivityMaxEvents < 10 || in.ActivityMaxEvents > 10000 {
		problem(w, 400, "invalid_settings", "Activity Max Events must be between 10 and 10000.")
		return
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		problem(w, 500, "database_error", "Could not save settings.")
		return
	}
	defer tx.Rollback()

	upsert := func(key, val string) error {
		_, err := tx.Exec("INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, val)
		return err
	}

	if !a.settingOverrides["session_ttl"] {
		err = upsert("session_ttl", sessionTTL.String())
	}
	if err != nil {
		problem(w, 500, "database_error", "Could not save settings.")
		return
	}
	if !a.settingOverrides["activity_max_age"] {
		err = upsert("activity_max_age", activityMaxAge.String())
	}
	if err != nil {
		problem(w, 500, "database_error", "Could not save settings.")
		return
	}
	if !a.settingOverrides["activity_max_events"] {
		err = upsert("activity_max_events", strconv.Itoa(in.ActivityMaxEvents))
	}
	if err != nil {
		problem(w, 500, "database_error", "Could not save settings.")
		return
	}
	if !a.settingOverrides["room_max_idle"] {
		err = upsert("room_max_idle", roomMaxIdle.String())
	}
	if err != nil {
		problem(w, 500, "database_error", "Could not save settings.")
		return
	}
	if !a.settingOverrides["public_rooms"] {
		err = upsert("public_rooms", strconv.FormatBool(in.PublicRooms))
	}
	if err != nil {
		problem(w, 500, "database_error", "Could not save settings.")
		return
	}

	if err := tx.Commit(); err != nil {
		problem(w, 500, "database_error", "Could not save settings.")
		return
	}

	a.mu.Lock()
	if !a.settingOverrides["session_ttl"] {
		a.sessionTTL = sessionTTL
	}
	if !a.settingOverrides["activity_max_age"] {
		a.activityMaxAge = activityMaxAge
	}
	if !a.settingOverrides["activity_max_events"] {
		a.activityMaxEvents = in.ActivityMaxEvents
	}
	if !a.settingOverrides["room_max_idle"] {
		a.roomMaxIdle = roomMaxIdle
	}
	if !a.settingOverrides["public_rooms"] {
		a.publicRooms = in.PublicRooms
	}
	a.mu.Unlock()

	w.WriteHeader(204)
}

func (a *application) adminReports(w http.ResponseWriter, r *http.Request, p principal) {
	var total int
	if err := a.db.QueryRow("SELECT count(*) FROM room_reports WHERE resolved_at IS NULL").Scan(&total); err != nil {
		problem(w, 500, "database_error", "Could not load reports.")
		return
	}
	rows, err := a.db.Query("SELECT id, room_id, reason, metadata_json, created_at FROM room_reports WHERE resolved_at IS NULL ORDER BY created_at DESC LIMIT 500")
	if err != nil {
		problem(w, 500, "database_error", "Could not load reports.")
		return
	}
	defer rows.Close()

	reports := []map[string]any{}
	for rows.Next() {
		var id, room, reason, metadata, created string
		if err := rows.Scan(&id, &room, &reason, &metadata, &created); err != nil {
			problem(w, 500, "database_error", "Could not load reports.")
			return
		}
		var snapshot any
		_ = json.Unmarshal([]byte(metadata), &snapshot)

		reports = append(reports, map[string]any{
			"id":        id,
			"roomId":    room,
			"roomLabel": roomLabel(room),
			"reason":    reason,
			"metadata":  snapshot,
			"createdAt": created,
		})
	}
	if err := rows.Err(); err != nil {
		problem(w, 500, "database_error", "Could not load reports.")
		return
	}
	writeJSON(w, 200, map[string]any{"reports": reports, "total": total})
}

func (a *application) resolveReport(w http.ResponseWriter, r *http.Request, p principal) {
	reportID := r.PathValue("reportId")
	result, err := a.db.Exec("UPDATE room_reports SET resolved_at=CURRENT_TIMESTAMP WHERE id=? AND resolved_at IS NULL", reportID)
	if err != nil {
		problem(w, 500, "database_error", "Could not resolve report.")
		return
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		problem(w, 404, "report_not_found", "Report not found or already resolved.")
		return
	}
	w.WriteHeader(204)
}

func (a *application) delistReport(w http.ResponseWriter, r *http.Request, p principal) {
	reportID := r.PathValue("reportId")

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		problem(w, 500, "database_error", "Could not delist room.")
		return
	}
	defer tx.Rollback()

	var room string
	if err := tx.QueryRow("SELECT room_id FROM room_reports WHERE id=?", reportID).Scan(&room); err != nil {
		problem(w, 404, "report_not_found", "Report not found.")
		return
	}

	result, err := tx.Exec("UPDATE room_reports SET resolved_at=CURRENT_TIMESTAMP, delisted_at=CURRENT_TIMESTAMP WHERE id=? AND resolved_at IS NULL", reportID)
	if err != nil {
		problem(w, 500, "database_error", "Could not delist room.")
		return
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		problem(w, 400, "report_already_resolved", "Report already resolved.")
		return
	}

	_, err = tx.Exec("UPDATE rooms SET visibility='unlisted', updated_at=CURRENT_TIMESTAMP WHERE id=?", room)
	if err != nil {
		problem(w, 500, "database_error", "Could not delist room.")
		return
	}

	if err := tx.Commit(); err != nil {
		problem(w, 500, "database_error", "Could not delist room.")
		return
	}
	a.refreshRoomAccess(r.Context(), room)
	w.WriteHeader(204)
}

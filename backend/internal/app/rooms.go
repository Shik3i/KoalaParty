package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

var youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
var roomIDPattern = regexp.MustCompile(`^[A-Z2-7]{16}$`)
var memberCapabilities = []string{"playback.play_pause", "playback.seek", "media.play_now", "queue.add", "queue.remove", "queue.reorder", "queue.skip", "queue.vote", "chat.send"}

const (
	maxRoomMembers = 100
	maxQueueItems  = 100
)

type media struct {
	ID         string  `json:"id"`
	ProviderID string  `json:"providerId"`
	Title      string  `json:"title"`
	Thumbnail  string  `json:"thumbnail"`
	Duration   float64 `json:"duration,omitempty"`
}
type queueItem struct {
	ID       string  `json:"id"`
	Position int     `json:"position"`
	Media    media   `json:"media"`
	Votes    int     `json:"votes"`
	Voted    bool    `json:"voted"`
	AddedBy  string  `json:"addedBy"`
	Start    float64 `json:"start"`
	// Next marks an item placed with "play next": it plays before voted items.
	Next     bool     `json:"next"`
	voterIDs []string `json:"-"`
}
type member struct {
	IdentityID    string          `json:"identityId"`
	DisplayName   string          `json:"displayName"`
	Role          string          `json:"role"`
	Active        bool            `json:"active"`
	Permissions   map[string]bool `json:"permissions"`
	AccountLinked bool            `json:"accountLinked"`
}
type playback struct {
	Media     *media           `json:"media"`
	Status    string           `json:"status"`
	Position  float64          `json:"position"`
	Rate      float64          `json:"rate"`
	Segments  []sponsorSegment `json:"segments"`
	Revision  int64            `json:"revision"`
	UpdatedAt string           `json:"updatedAt"`
	// SkipVotes counts votes to skip the current video; SkipNeeded is the
	// majority of connected people required. SkipVoted is personalized.
	SkipVotes  int  `json:"skipVotes"`
	SkipNeeded int  `json:"skipNeeded"`
	SkipVoted  bool `json:"skipVoted"`
	// StartsAt (server Unix ms) is set while a countdown runs: the video is
	// "playing" but everyone holds at Position until then.
	StartsAt   int64 `json:"startsAt"`
	AutoPaused bool  `json:"autoPaused"`
	// Duration is the current video's length once a viewer reported it, else 0.
	Duration   float64  `json:"duration"`
	skipVoters []string `json:"-"`
}
type event struct {
	ID        string         `json:"id"`
	ActorID   string         `json:"actorId,omitempty"`
	ActorName string         `json:"actorName,omitempty"`
	Type      string         `json:"type"`
	Payload   map[string]any `json:"payload"`
	CreatedAt string         `json:"createdAt"`
}
type snapshot struct {
	ID                 string      `json:"id"`
	Label              string      `json:"label"`
	Visibility         string      `json:"visibility"`
	Me                 string      `json:"me"`
	Members            []member    `json:"members"`
	Queue              []queueItem `json:"queue"`
	History            []media     `json:"history"`
	QueueLoop          bool        `json:"queueLoop"`
	SponsorBlock       bool        `json:"sponsorBlock"`
	Playback           playback    `json:"playback"`
	Events             []event     `json:"events"`
	Revision           int64       `json:"revision"`
	PublicRoomsEnabled bool        `json:"publicRoomsEnabled"`
	SearchEnabled      bool        `json:"searchEnabled"`
	Slug               string      `json:"slug"`
	Mode               string      `json:"mode"`
	WaitForAll         bool        `json:"waitForAll"`
	CountdownSeconds   int         `json:"countdownSeconds"`
	ScheduledAt        int64       `json:"scheduledAt"`
	// ServerTime is the server clock (Unix ms) at which Playback.Position was
	// extrapolated, so clients can anchor it independent of network latency.
	ServerTime int64 `json:"serverTime"`
	// EventsPartial marks a broadcast carrying only the newest events; clients
	// merge them into the list they already have.
	EventsPartial     bool `json:"eventsPartial,omitempty"`
	allowedIdentities map[string]bool
}

func (s snapshot) forIdentity(identity string) snapshot {
	personalized := s
	personalized.Me = identity
	personalized.Playback.SkipVoted = contains(s.Playback.skipVoters, identity)
	if len(s.Queue) == 0 {
		return personalized
	}
	personalized.Queue = append([]queueItem(nil), s.Queue...)
	for index := range personalized.Queue {
		if s.Queue[index].voterIDs == nil {
			continue
		}
		personalized.Queue[index].Voted = false
		for _, voterID := range s.Queue[index].voterIDs {
			if voterID == identity {
				personalized.Queue[index].Voted = true
				break
			}
		}
	}
	return personalized
}

func newID(bytes int) string {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("secure random ID generation failed: %v", err))
	}
	return strings.TrimRight(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), "=")
}

// displayLabel is the owner-chosen room name, or the generated label.
func displayLabel(id string, name sql.NullString) string {
	if name.Valid && name.String != "" {
		return name.String
	}
	return roomLabel(id)
}
func roomLabel(id string) string {
	var n uint64
	for _, c := range []byte(id) {
		n = n*31 + uint64(c)
	}
	i := n % uint64(len(nameAnimals))
	adjective := nameAdjectives[(n/131)%uint64(len(nameAdjectives))]
	return fmt.Sprintf("%s %s %s", nameEmojis[i], adjective, nameAnimals[i])
}
func (a *application) createRoom(w http.ResponseWriter, r *http.Request, p principal) {
	id := newID(10)
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		problem(w, 500, "database_error", "Could not create room.")
		return
	}
	defer tx.Rollback()
	_, e = tx.Exec("INSERT INTO rooms(id,owner_identity_id) VALUES(?,?)", id, p.IdentityID)
	if e == nil {
		_, e = tx.Exec("INSERT INTO room_members(room_id,identity_id,role) VALUES(?,?,'owner')", id, p.IdentityID)
	}
	if e == nil {
		// A fresh room starts empty; the first added video starts automatically.
		_, e = tx.Exec("INSERT INTO playback_states(room_id,status) VALUES(?,'paused')", id)
	}
	if e == nil {
		e = a.insertEventTx(tx, id, p.IdentityID, "room.created", map[string]any{})
	}
	if e != nil {
		problem(w, 500, "database_error", "Could not create room.")
		return
	}
	if e = tx.Commit(); e != nil {
		problem(w, 500, "database_error", "Could not create room.")
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "label": roomLabel(id)})
}
func (a *application) roomSnapshot(w http.ResponseWriter, r *http.Request, p principal) {
	id := r.PathValue("roomId")
	s, e := a.joinAndSnapshot(r.Context(), id, p)
	if e != nil {
		roomProblem(w, e)
		return
	}
	writeJSON(w, 200, s)
}
func (a *application) roomPreviews(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.IDs) > 5 {
		problem(w, 400, "too_many_rooms", "At most five room previews can be requested.")
		return
	}
	out := []map[string]any{}
	seen := map[string]bool{}
	for _, rawID := range in.IDs {
		id := strings.ToUpper(strings.TrimSpace(rawID))
		if seen[id] || !roomIDPattern.MatchString(id) {
			continue
		}
		seen[id] = true
		var title, thumbnail, status, updatedAt string
		var name sql.NullString
		var position, playbackRate float64
		var duration sql.NullFloat64
		err := a.db.QueryRowContext(r.Context(), `SELECT r.name,coalesce(m.title,''),coalesce(m.thumbnail_url,''),p.status,p.position_seconds,p.playback_rate,p.updated_at,m.duration_seconds
			FROM rooms r JOIN identities i ON i.id=? JOIN playback_states p ON p.room_id=r.id LEFT JOIN media_items m ON m.id=p.current_media_id
			WHERE r.id=? AND r.deleted_at IS NULL AND EXISTS (
				SELECT 1 FROM room_members rm JOIN identities i ON i.id=rm.identity_id
				WHERE rm.room_id=r.id AND (i.id=? OR (i.account_id IS NOT NULL AND i.account_id=?))
			) AND `+roomAccessSQL, p.IdentityID, id, p.IdentityID, p.AccountID).Scan(&name, &title, &thumbnail, &status, &position, &playbackRate, &updatedAt, &duration)
		if err != nil {
			continue
		}
		if status == "playing" {
			if updated, parseErr := time.Parse("2006-01-02 15:04:05", updatedAt); parseErr == nil {
				position += max(0, time.Since(updated.UTC()).Seconds()) * playbackRate
			}
		}
		if duration.Valid && position > duration.Float64 {
			position = duration.Float64
		}
		out = append(out, map[string]any{"id": id, "label": displayLabel(id, name), "title": title, "thumbnail": thumbnail, "status": status, "position": position, "participants": a.hub.activeCount(id)})
	}
	writeJSON(w, 200, out)
}
func roomProblem(w http.ResponseWriter, e error) {
	switch e.Error() {
	case "not_found":
		problem(w, 404, "room_not_found", "Room was not found.")
	case "banned":
		problem(w, 403, "banned", "You are banned from this room.")
	case "account_required":
		problem(w, 403, "account_required", "This room requires an account.")
	case "not_allowed":
		problem(w, 403, "not_allowed", "You are not allowed to join this room.")
	case "room_full":
		problem(w, 409, "room_full", "This room has reached its participant limit.")
	default:
		problem(w, 500, "database_error", "Room request failed.")
	}
}
func (a *application) joinAndSnapshot(ctx context.Context, id string, p principal) (snapshot, error) {
	if !roomIDPattern.MatchString(id) {
		return snapshot{}, errors.New("not_found")
	}
	tx, e := a.db.BeginTx(ctx, nil)
	if e != nil {
		return snapshot{}, e
	}
	defer tx.Rollback()
	var visibility, owner string
	e = tx.QueryRowContext(ctx, "SELECT visibility,owner_identity_id FROM rooms WHERE id=? AND deleted_at IS NULL", id).Scan(&visibility, &owner)
	if e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return snapshot{}, errors.New("not_found")
		}
		return snapshot{}, e
	}
	var banned int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM room_bans WHERE room_id=? AND revoked_at IS NULL AND (identity_id=? OR (account_id IS NOT NULL AND account_id=?))`, id, p.IdentityID, p.AccountID).Scan(&banned); e != nil {
		return snapshot{}, e
	}
	if banned > 0 {
		return snapshot{}, errors.New("banned")
	}
	if visibility == "private" || visibility == "friends_only" {
		if p.AccountID == "" {
			return snapshot{}, errors.New("account_required")
		}
		allowed := p.IdentityID == owner
		if visibility == "private" && !allowed {
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM room_invites WHERE room_id=? AND account_id=?", id, p.AccountID).Scan(&banned); e != nil {
				return snapshot{}, e
			}
			allowed = banned > 0
		}
		if visibility == "friends_only" && !allowed {
			var ownerAccount sql.NullString
			if e = tx.QueryRowContext(ctx, "SELECT account_id FROM identities WHERE id=?", owner).Scan(&ownerAccount); e != nil {
				return snapshot{}, e
			}
			if ownerAccount.Valid {
				if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM friendships WHERE status='accepted' AND ((requester_account_id=? AND addressee_account_id=?) OR (requester_account_id=? AND addressee_account_id=?))`, ownerAccount.String, p.AccountID, p.AccountID, ownerAccount.String).Scan(&banned); e != nil {
					return snapshot{}, e
				}
				allowed = banned > 0
			}
		}
		if !allowed {
			return snapshot{}, errors.New("not_allowed")
		}
	}
	var existingMember int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM room_members WHERE room_id=? AND identity_id=?", id, p.IdentityID).Scan(&existingMember); e != nil {
		return snapshot{}, e
	}
	res, e := tx.ExecContext(ctx, "INSERT INTO room_members(room_id,identity_id,role) VALUES(?,?,'member') ON CONFLICT(room_id,identity_id) DO NOTHING", id, p.IdentityID)
	if e != nil {
		return snapshot{}, e
	}
	inserted, e := res.RowsAffected()
	if e != nil {
		return snapshot{}, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE room_members SET last_seen_at=CURRENT_TIMESTAMP WHERE room_id=? AND identity_id=?", id, p.IdentityID); e != nil {
		return snapshot{}, e
	}
	if inserted == 1 {
		if e = a.insertEventTx(tx, id, p.IdentityID, "member.joined", map[string]any{}); e != nil {
			return snapshot{}, e
		}
		if _, e = tx.ExecContext(ctx, "UPDATE rooms SET revision=revision+1,last_active_at=CURRENT_TIMESTAMP WHERE id=?", id); e != nil {
			return snapshot{}, e
		}
	}
	if e = tx.Commit(); e != nil {
		return snapshot{}, e
	}
	return a.snapshot(ctx, id, p.IdentityID)
}
func (a *application) snapshot(ctx context.Context, id, me string) (snapshot, error) {
	s := snapshot{ID: id, Label: roomLabel(id), Me: me, Members: []member{}, Queue: []queueItem{}, History: []media{}, Events: []event{}, PublicRoomsEnabled: a.getPublicRooms(), SearchEnabled: a.youtube != nil}
	tx, e := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return s, e
	}
	defer tx.Rollback()
	s.allowedIdentities = map[string]bool{}
	var name sql.NullString
	var slug, scheduledAt sql.NullString
	if e := tx.QueryRowContext(ctx, "SELECT visibility,revision,queue_loop,sponsorblock_enabled,name,slug,mode,wait_for_all,countdown_seconds,scheduled_at FROM rooms WHERE id=?", id).Scan(&s.Visibility, &s.Revision, &s.QueueLoop, &s.SponsorBlock, &name, &slug, &s.Mode, &s.WaitForAll, &s.CountdownSeconds, &scheduledAt); e != nil {
		return s, e
	}
	s.Label = displayLabel(id, name)
	s.Slug = slug.String
	if scheduledAt.Valid {
		if at, parseErr := time.Parse(time.RFC3339, scheduledAt.String); parseErr == nil {
			s.ScheduledAt = at.UnixMilli()
		}
	}
	rows, e := tx.QueryContext(ctx, "SELECT i.id,i.display_name,m.role,i.account_id,"+roomAccessSQL+" FROM room_members m JOIN identities i ON i.id=m.identity_id JOIN rooms r ON r.id=m.room_id WHERE m.room_id=? ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END,i.display_name", id)
	if e != nil {
		return s, e
	}
	for rows.Next() {
		var m member
		var account sql.NullString
		var eligible bool
		m.Permissions = map[string]bool{}
		if e = rows.Scan(&m.IdentityID, &m.DisplayName, &m.Role, &account, &eligible); e != nil {
			rows.Close()
			return s, e
		}
		m.AccountLinked = account.Valid
		s.allowedIdentities[m.IdentityID] = eligible
		for _, c := range memberCapabilities {
			m.Permissions[c] = modeAllows(s.Mode, c)
		}
		s.Members = append(s.Members, m)
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return s, e
	}
	rows.Close()
	memberIndex := make(map[string]int, len(s.Members))
	activeIdentities := a.hub.activeIdentities(id)
	for i := range s.Members {
		memberIndex[s.Members[i].IdentityID] = i
		s.Members[i].Active = activeIdentities[s.Members[i].IdentityID]
	}
	permissionRows, queryErr := tx.QueryContext(ctx, "SELECT identity_id,permission,allowed FROM room_permissions WHERE room_id=?", id)
	if queryErr != nil {
		return s, queryErr
	}
	for permissionRows.Next() {
		var identityID, capability string
		var allowed bool
		if e = permissionRows.Scan(&identityID, &capability, &allowed); e != nil {
			permissionRows.Close()
			return s, e
		}
		if index, ok := memberIndex[identityID]; ok && s.Members[index].Role == "member" {
			s.Members[index].Permissions[capability] = allowed
		}
	}
	if e = permissionRows.Err(); e != nil {
		permissionRows.Close()
		return s, e
	}
	permissionRows.Close()
	q, e := tx.QueryContext(ctx, `SELECT q.id,q.position,m.id,m.provider_media_id,coalesce(m.title,''),coalesce(m.thumbnail_url,''),coalesce(m.duration_seconds,0),count(v.identity_id),coalesce(group_concat(v.identity_id, char(31)),''),coalesce(ai.display_name,''),q.start_seconds,q.pinned FROM room_queue_items q JOIN media_items m ON m.id=q.media_id LEFT JOIN identities ai ON ai.id=q.added_by_identity_id LEFT JOIN queue_votes v ON v.queue_item_id=q.id AND v.room_id=q.room_id WHERE q.room_id=? GROUP BY q.id ORDER BY q.pinned DESC,count(v.identity_id) DESC,q.position`, id)
	if e != nil {
		return s, e
	}
	for q.Next() {
		var x queueItem
		var voterIDs string
		if e = q.Scan(&x.ID, &x.Position, &x.Media.ID, &x.Media.ProviderID, &x.Media.Title, &x.Media.Thumbnail, &x.Media.Duration, &x.Votes, &voterIDs, &x.AddedBy, &x.Start, &x.Next); e != nil {
			q.Close()
			return s, e
		}
		x.voterIDs = []string{}
		if voterIDs != "" {
			x.voterIDs = strings.Split(voterIDs, string(rune(31)))
		}
		x.Voted = false
		for _, voterID := range x.voterIDs {
			if voterID == me {
				x.Voted = true
				break
			}
		}
		s.Queue = append(s.Queue, x)
	}
	if e = q.Err(); e != nil {
		q.Close()
		return s, e
	}
	q.Close()
	historyRows, e := tx.QueryContext(ctx, `SELECT m.id,m.provider_media_id,coalesce(m.title,''),coalesce(m.thumbnail_url,'') FROM room_history h JOIN media_items m ON m.id=h.media_id WHERE h.room_id=? ORDER BY h.played_at DESC,h.rowid DESC LIMIT 20`, id)
	if e != nil {
		return s, e
	}
	for historyRows.Next() {
		var item media
		if e = historyRows.Scan(&item.ID, &item.ProviderID, &item.Title, &item.Thumbnail); e != nil {
			historyRows.Close()
			return s, e
		}
		s.History = append(s.History, item)
	}
	if e = historyRows.Err(); e != nil {
		historyRows.Close()
		return s, e
	}
	historyRows.Close()
	var mid, title, thumb, provider sql.NullString
	var duration sql.NullFloat64
	if e = tx.QueryRowContext(ctx, `SELECT p.status,p.position_seconds,p.playback_rate,p.revision,p.updated_at,p.auto_paused,m.id,m.provider_media_id,m.title,m.thumbnail_url,m.duration_seconds FROM playback_states p LEFT JOIN media_items m ON m.id=p.current_media_id WHERE p.room_id=?`, id).Scan(&s.Playback.Status, &s.Playback.Position, &s.Playback.Rate, &s.Playback.Revision, &s.Playback.UpdatedAt, &s.Playback.AutoPaused, &mid, &provider, &title, &thumb, &duration); e != nil {
		return s, e
	}
	// Always emit an array, never null: a nil slice would marshal to JSON null and
	// crash the client's segment filter when SponsorBlock is on but nothing is cached.
	s.Playback.Segments = []sponsorSegment{}
	s.Playback.skipVoters = []string{}
	s.Playback.SkipNeeded = skipVotesNeeded(len(activeIdentities))
	if mid.Valid {
		voterRows, voterErr := tx.QueryContext(ctx, "SELECT identity_id FROM skip_votes WHERE room_id=? AND media_id=?", id, mid.String)
		if voterErr != nil {
			return s, voterErr
		}
		for voterRows.Next() {
			var voter string
			if e = voterRows.Scan(&voter); e != nil {
				voterRows.Close()
				return s, e
			}
			if activeIdentities[voter] {
				s.Playback.skipVoters = append(s.Playback.skipVoters, voter)
			}
		}
		if err := voterRows.Err(); err != nil {
			voterRows.Close()
			return s, err
		}
		voterRows.Close()
		s.Playback.SkipVotes = len(s.Playback.skipVoters)
		s.Playback.SkipVoted = contains(s.Playback.skipVoters, me)
		s.Playback.Media = &media{ID: mid.String, ProviderID: provider.String, Title: title.String, Thumbnail: thumb.String}
		s.Playback.Duration = duration.Float64
		// Surface any already-cached SponsorBlock segments for the current video when
		// the room has it enabled. This never fetches (that happens in the background
		// on media activation) so building a snapshot stays fast and offline-safe.
		if s.SponsorBlock && a.segments != nil {
			if cached := a.segments.peek(provider.String); cached != nil {
				s.Playback.Segments = cached
			}
		}
	}
	now := time.Now()
	s.ServerTime = now.UnixMilli()
	if s.Playback.Status == "playing" {
		// The layout also accepts the stored millisecond fraction.
		if updated, err := time.Parse("2006-01-02 15:04:05", s.Playback.UpdatedAt); err == nil {
			// Media advances `rate` seconds per wall-clock second while playing, so the
			// elapsed-time extrapolation must scale by the playback rate.
			// A future anchor is a countdown: hold at the position until it starts.
			if elapsed := now.Sub(updated.UTC()); elapsed > 0 {
				s.Playback.Position += elapsed.Seconds() * s.Playback.Rate
				// A room left playing keeps no clock beyond the video's end, so
				// whoever returns later lands on the end and the queue moves on.
				if s.Playback.Duration > 0 {
					s.Playback.Position = min(s.Playback.Position, s.Playback.Duration)
				}
			} else {
				s.Playback.StartsAt = updated.UTC().UnixMilli()
			}
		}
	}
	er, e := tx.QueryContext(ctx, `SELECT e.id,coalesce(e.actor_identity_id,''),coalesce(i.display_name,''),e.event_type,e.payload_json,e.created_at FROM room_events e LEFT JOIN identities i ON i.id=e.actor_identity_id WHERE e.room_id=? ORDER BY e.created_at DESC,e.rowid DESC LIMIT 200`, id)
	if e != nil {
		return s, e
	}
	for er.Next() {
		var x event
		var raw string
		if e = er.Scan(&x.ID, &x.ActorID, &x.ActorName, &x.Type, &raw, &x.CreatedAt); e != nil {
			er.Close()
			return s, e
		}
		if e = json.Unmarshal([]byte(raw), &x.Payload); e != nil {
			er.Close()
			return s, e
		}
		s.Events = append(s.Events, x)
	}
	if e = er.Err(); e != nil {
		er.Close()
		return s, e
	}
	er.Close()
	// Timestamps have one-second resolution; the insertion order breaks ties, so
	// reverse the newest-first rows instead of re-sorting by time.
	slices.Reverse(s.Events)
	return s, tx.Commit()
}

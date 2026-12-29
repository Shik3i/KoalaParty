package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// youtubeTitleClient performs the best-effort oEmbed metadata lookup. Titles are
// a nicety, so the timeout is short and every failure degrades to the caller's
// fallback.
var youtubeTitleClient = &http.Client{Timeout: 4 * time.Second}

// fallbackTitle is the title stored immediately when a video is queued, before
// any network lookup: the caller's title, or a stable placeholder. It never
// blocks, so adding a video is always instant even when the server cannot reach
// YouTube. The real title is filled in afterwards by enrichTitle.
func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	count := 0
	for i := range s {
		if count == max {
			return strings.TrimSpace(s[:i])
		}
		count++
	}
	return s
}

func fallbackTitle(clientTitle, videoID string) string {
	title := strings.TrimSpace(clientTitle)
	if title == "" {
		title = "YouTube video " + videoID
	}
	return truncateRunes(title, 200)
}

// titleLookupBatch bounds parallel oEmbed requests and how many titles are
// collected before the affected rooms are rebroadcast once.
const titleLookupBatch = 6

var (
	enrichSem      = make(chan struct{}, 2)
	enrichInflight struct {
		mu  sync.Mutex
		ids map[string]chan struct{}
	}
)

func claimEnrichIDs(ctx context.Context, videoIDs []string) ([]string, []chan struct{}) {
	enrichInflight.mu.Lock()
	defer enrichInflight.mu.Unlock()
	if enrichInflight.ids == nil {
		enrichInflight.ids = map[string]chan struct{}{}
	}
	claimed := make([]string, 0, len(videoIDs))
	var wait []chan struct{}
	for _, id := range videoIDs {
		if ch, busy := enrichInflight.ids[id]; busy {
			wait = append(wait, ch)
		} else {
			ch = make(chan struct{})
			enrichInflight.ids[id] = ch
			claimed = append(claimed, id)
		}
	}
	_ = ctx
	return claimed, wait
}

func releaseEnrichIDs(videoIDs []string) {
	enrichInflight.mu.Lock()
	defer enrichInflight.mu.Unlock()
	for _, id := range videoIDs {
		if ch, ok := enrichInflight.ids[id]; ok {
			close(ch)
			delete(enrichInflight.ids, id)
		}
	}
}

func (a *application) enrichTitles(videoIDs []string) {
	defer func() {
		if recover() != nil {
			loggerWithWriter(a.logger).Error("enrichTitles panic")
		}
	}()
	if a.fetchTitle == nil {
		return
	}
	bgCtx := a.bgCtx
	if bgCtx == nil {
		bgCtx = context.Background()
	}
	claimed, wait := claimEnrichIDs(bgCtx, videoIDs)
	if len(claimed) == 0 {
		for _, ch := range wait {
			select {
			case <-ch:
			case <-bgCtx.Done():
				return
			}
		}
		return
	}
	defer releaseEnrichIDs(claimed)
	select {
	case enrichSem <- struct{}{}:
		defer func() { <-enrichSem }()
	case <-bgCtx.Done():
		return
	}
	pending := make([]string, 0, len(claimed))
	for _, videoID := range claimed {
		var title string
		// Titles already resolved for an earlier room need no second request.
		if a.db.QueryRowContext(bgCtx, "SELECT coalesce(title,'') FROM media_items WHERE id=?", "YT"+videoID).Scan(&title) == nil && title != fallbackTitle("", videoID) {
			continue
		}
		pending = append(pending, videoID)
	}
	for start := 0; start < len(pending); start += titleLookupBatch {
		if bgCtx.Err() != nil {
			return
		}
		batch := pending[start:min(start+titleLookupBatch, len(pending))]
		titles := make([]string, len(batch))
		var wg sync.WaitGroup
		for i, videoID := range batch {
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() {
					if recover() != nil {
						loggerWithWriter(a.logger).Error("title lookup panic")
					}
				}()
				ctx, cancel := context.WithTimeout(bgCtx, 6*time.Second)
				defer cancel()
				titles[i] = a.fetchTitle(ctx, videoID)
			}()
		}
		wg.Wait()
		affected := map[string]bool{}
		for i, videoID := range batch {
			title := titles[i]
			if title == "" {
				continue
			}
			title = truncateRunes(title, 200)
			mediaID := "YT" + videoID
			res, err := a.db.ExecContext(bgCtx, "UPDATE media_items SET title=? WHERE id=? AND title<>?", title, mediaID, title)
			if err != nil {
				continue
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			for _, room := range a.roomsShowingMedia(mediaID) {
				affected[room] = true
			}
		}
		for room := range affected {
			if !a.hub.activeRoom(room) || bgCtx.Err() != nil {
				continue
			}
			if s, err := a.snapshot(bgCtx, room, ""); err == nil {
				a.hub.broadcast(room, s)
			}
		}
	}
}

// roomsShowingMedia lists rooms whose current video or queue contains mediaID.
func (a *application) roomsShowingMedia(mediaID string) []string {
	rows, err := a.db.Query(`SELECT DISTINCT room_id FROM (
		SELECT room_id FROM playback_states WHERE current_media_id=?
		UNION SELECT room_id FROM room_queue_items WHERE media_id=?
	)`, mediaID, mediaID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var rooms []string
	for rows.Next() {
		var room string
		if rows.Scan(&room) == nil {
			rooms = append(rooms, room)
		}
	}
	return rooms
}

// fetchYouTubeTitle resolves the human-readable title for a video via YouTube's
// public oEmbed endpoint. It returns "" on any error so callers keep their
// placeholder. This is the only outbound request KoalaParty makes to YouTube and
// it can be disabled with KOALAPARTY_YOUTUBE_METADATA=false.
func fetchYouTubeTitle(ctx context.Context, videoID string) string {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	endpoint := "https://www.youtube.com/oembed?format=json&url=" +
		url.QueryEscape("https://www.youtube.com/watch?v="+videoID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "application/json")
	resp, err := youtubeTitleClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var payload struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.Title)
}

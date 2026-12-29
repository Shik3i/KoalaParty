package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"
)

// sponsorSegment is a time range within a video that SponsorBlock recommends
// skipping, together with the reason it exists.
type sponsorSegment struct {
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Category string  `json:"category"`
}

// sponsorCategories are the segment categories KoalaParty asks SponsorBlock about.
// Only "skip" action segments are used; the room decides which of these to act on.
var sponsorCategories = []string{"sponsor", "selfpromo", "interaction", "intro", "outro", "preview", "music_offtopic"}

// sponsorSkipCategories are the categories a room actually skips (the others are
// fetched for display only, e.g. the outro cue). Keep in sync with
// SKIPPED_SPONSOR_CATEGORIES in frontend/src/lib/room.ts.
var sponsorSkipCategories = []string{"sponsor", "selfpromo", "intro", "outro", "interaction"}

// mergedSponsorEnd extends a matched skip segment's end across any overlapping or
// adjacent (<= 0.5s gap) skippable segments so one server jump clears the whole block.
func mergedSponsorEnd(known []sponsorSegment, matched sponsorSegment) float64 {
	end := matched.End
	changed := true
	for changed {
		changed = false
		for _, seg := range known {
			if !contains(sponsorSkipCategories, seg.Category) {
				continue
			}
			if seg.Start <= end+0.5 && seg.End > end {
				end = seg.End
				changed = true
			}
		}
	}
	return end
}

// The public SponsorBlock API regularly needs several seconds under load; a tight
// timeout made lookups fail at random and the video then never skipped.
var sponsorBlockClient = &http.Client{Timeout: 12 * time.Second}

// sponsorAPIBase is the SponsorBlock API root. It is a var so tests can point it at
// a local server. The segment data is licensed CC BY-NC-SA 4.0 and requires
// attribution wherever it is surfaced.
var sponsorAPIBase = "https://sponsor.ajay.app"

// sponsorResponseLimit caps the hash-prefix response. A prefix bucket holds every
// video sharing four hex characters, so popular buckets are far larger than one
// video's data; truncating them made the JSON undecodable.
const sponsorResponseLimit = 8 << 20

// errSponsorBlockStatus marks an unexpected HTTP status (rate limit, outage).
var errSponsorBlockStatus = errors.New("sponsorblock unexpected status")

// fetchSponsorSegments returns the SponsorBlock skip segments for a video. It uses
// the privacy-preserving hash-prefix endpoint, so the full video ID is never sent
// to SponsorBlock — only the first four hex characters of its SHA-256, which match
// many videos. "No segments" (404 or an empty match) is a nil slice with a nil
// error; anything that prevented an answer (network, timeout, 429/5xx, a broken
// body) is an error, so callers can retry instead of caching a false "nothing".
func fetchSponsorSegments(ctx context.Context, videoID string) ([]sponsorSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	sum := sha256.Sum256([]byte(videoID))
	prefix := hex.EncodeToString(sum[:])[:4]
	categories, _ := json.Marshal(sponsorCategories)
	endpoint := fmt.Sprintf("%s/api/skipSegments/%s?categories=%s&actionTypes=%s",
		sponsorAPIBase, prefix, url.QueryEscape(string(categories)), url.QueryEscape(`["skip"]`))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "KoalaParty (+https://github.com/Shik3i/KoalaParty)")
	resp, err := sponsorBlockClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil // no segments exist for this hash prefix
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w %d", errSponsorBlockStatus, resp.StatusCode)
	}
	var payload []struct {
		VideoID  string `json:"videoID"`
		Segments []struct {
			Category   string    `json:"category"`
			ActionType string    `json:"actionType"`
			Segment    []float64 `json:"segment"`
		} `json:"segments"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, sponsorResponseLimit)).Decode(&payload); err != nil {
		return nil, err
	}
	var out []sponsorSegment
	for _, video := range payload {
		if video.VideoID != videoID {
			continue // Other videos sharing our hash prefix.
		}
		for _, s := range video.Segments {
			if s.ActionType != "skip" || len(s.Segment) != 2 {
				continue
			}
			start, end := s.Segment[0], s.Segment[1]
			if end <= start || start < 0 || end > 24*60*60 || !contains(sponsorCategories, s.Category) {
				continue
			}
			out = append(out, sponsorSegment{Start: start, End: end, Category: s.Category})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, nil
}

// segmentCache memoizes segment lookups so repeated joins and rebroadcasts for the
// same video do not each hit SponsorBlock. Found segments live for ttl, a confirmed
// "no segments" for emptyTTL (new uploads gain segments quickly), and a failed
// lookup only for failTTL — it merely stops joins from hammering a struggling API.
// A failure never replaces segments that were already known.
type segmentCache struct {
	mu       sync.Mutex
	entries  map[string]segmentCacheEntry
	inflight map[string]*segmentFetch
	order    []string // insertion order, for simple size-capped eviction
	ttl      time.Duration
	emptyTTL time.Duration
	failTTL  time.Duration
	max      int
	now      func() time.Time
	fetch    func(ctx context.Context, videoID string) ([]sponsorSegment, error)
}

type segmentCacheEntry struct {
	segments []sponsorSegment
	expires  time.Time
	failed   bool
}
type segmentFetch struct {
	done chan struct{}
	ok   bool
}

func newSegmentCache(fetch func(ctx context.Context, videoID string) ([]sponsorSegment, error)) *segmentCache {
	return &segmentCache{
		entries:  map[string]segmentCacheEntry{},
		inflight: map[string]*segmentFetch{},
		ttl:      time.Hour,
		emptyTTL: 20 * time.Minute,
		failTTL:  30 * time.Second,
		max:      2048,
		now:      time.Now,
		fetch:    fetch,
	}
}

// peek returns the known segments without ever fetching, so snapshot building stays
// fast and side-effect free. Expired entries are still served (segments rarely
// change): letting them vanish made long videos stop skipping after an hour,
// because the next broadcast replaced the client's list with an empty one.
func (c *segmentCache) touchLRU(videoID string) {
	for i, id := range c.order {
		if id == videoID {
			c.order = append(c.order[:i], c.order[i+1:]...)
			break
		}
	}
	c.order = append(c.order, videoID)
	for len(c.order) > c.max {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
}

func (c *segmentCache) peek(videoID string) []sponsorSegment {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[videoID]
	if ok {
		c.touchLRU(videoID)
	}
	return entry.segments
}

// has reports whether a fresh entry is cached (a found or empty result, or a
// recent failure), so callers can skip a redundant fetch and rebroadcast.
func (c *segmentCache) has(videoID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[videoID]
	return ok && c.now().Before(entry.expires)
}

// get returns the segments for a video, fetching on a miss. ok is false when the
// lookup failed; a fresh failure is not served from the cache, so a caller that
// wants to retry always reaches SponsorBlock again.
func (c *segmentCache) get(ctx context.Context, videoID string) (segments []sponsorSegment, ok bool) {
	c.mu.Lock()
	if entry, found := c.entries[videoID]; found && !entry.failed && c.now().Before(entry.expires) {
		c.touchLRU(videoID)
		c.mu.Unlock()
		return entry.segments, true
	}
	if pending, found := c.inflight[videoID]; found {
		c.mu.Unlock()
		select {
		case <-pending.done:
			return c.peek(videoID), pending.ok
		case <-ctx.Done():
			return nil, false
		}
	}
	pending := &segmentFetch{done: make(chan struct{})}
	c.inflight[videoID] = pending
	c.mu.Unlock()

	var err error
	finished := false
	defer func() {
		c.mu.Lock()
		delete(c.inflight, videoID)
		if finished {
			previous := c.entries[videoID]
			c.touchLRU(videoID)
			entry := segmentCacheEntry{segments: segments, expires: c.now().Add(c.ttl)}
			switch {
			case err != nil:
				entry = segmentCacheEntry{segments: previous.segments, expires: c.now().Add(c.failTTL), failed: true}
			case len(segments) == 0:
				entry.expires = c.now().Add(c.emptyTTL)
			}
			c.entries[videoID] = entry
			pending.ok = err == nil
		}
		close(pending.done)
		c.mu.Unlock()
	}()
	segments, err = c.fetch(ctx, videoID)
	finished = true
	if err != nil {
		// The deferred update has not run yet: this is the previous (still valid)
		// entry, which a failed lookup keeps serving.
		return c.peek(videoID), false
	}
	return segments, true
}

// sponsorRetryDelays are the pauses before the second and third lookup attempt.
// It is a var so tests can run without waiting.
var sponsorRetryDelays = []time.Duration{3 * time.Second, 10 * time.Second}

// enrichSegments fetches the SponsorBlock segments for a freshly activated video in
// the background (populating the cache) and, once resolved, rebroadcasts the room so
// every client receives them and can skip in sync. A failed lookup is retried with
// backoff while the room is still active, so one slow answer from SponsorBlock no
// longer means "never skips". Runs in its own goroutine; failures never affect
// playback.
func (a *application) enrichSegments(room, videoID string) {
	// A panic in a bare goroutine would crash the whole process, unlike one inside an
	// HTTP handler; never let background work take the server down.
	defer func() {
		if recover() != nil {
			loggerWithWriter(a.logger).Error("enrichSegments panic", "room_hash", shortHash(room))
		}
	}()
	if a.segments == nil || a.segments.has(videoID) {
		return // disabled, or already cached — no fetch and no redundant rebroadcast
	}
	bgCtx := a.bgCtx
	if bgCtx == nil {
		bgCtx = context.Background()
	}
	ok := false
	for attempt := 0; attempt <= len(sponsorRetryDelays); attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(sponsorRetryDelays[attempt-1])
			select {
			case <-bgCtx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if !a.hub.activeRoom(room) {
				return
			}
		}
		ctx, cancel := context.WithTimeout(bgCtx, 15*time.Second)
		_, ok = a.segments.get(ctx, videoID)
		cancel()
		if ok {
			break
		}
	}
	if !ok {
		if a.logger != nil {
			a.logger.Warn("sponsorblock lookup failed", "room_hash", shortHash(room), "attempts", len(sponsorRetryDelays)+1)
		}
		return
	}
	if !a.hub.activeRoom(room) || bgCtx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(bgCtx, 8*time.Second)
	defer cancel()
	if s, err := a.snapshot(ctx, room, ""); err == nil {
		a.hub.broadcast(room, s)
	}
}

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchSponsorSegmentsPrivacyAndFiltering(t *testing.T) {
	const videoID = "dQw4w9WgXcQ"
	sum := sha256.Sum256([]byte(videoID))
	wantPrefix := hex.EncodeToString(sum[:])[:4]

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The full video ID must never appear in the request — only the hash prefix.
		if strings.Contains(r.URL.String(), videoID) {
			t.Errorf("request leaked the full video ID: %s", r.URL)
		}
		if !strings.HasSuffix(r.URL.Path, "/api/skipSegments/"+wantPrefix) {
			t.Errorf("unexpected path %q, want hash prefix %q", r.URL.Path, wantPrefix)
		}
		w.Header().Set("Content-Type", "application/json")
		// Two videos share this hash prefix; only ours must be returned, and a
		// non-skip / unknown-category / inverted segment must be dropped.
		_, _ = w.Write([]byte(`[
			{"videoID":"` + videoID + `","segments":[
				{"category":"sponsor","actionType":"skip","segment":[10.5,20.0]},
				{"category":"intro","actionType":"skip","segment":[0,5]},
				{"category":"highlight","actionType":"poi","segment":[30,30]},
				{"category":"sponsor","actionType":"mute","segment":[40,50]},
				{"category":"unknown","actionType":"skip","segment":[60,70]},
				{"category":"sponsor","actionType":"skip","segment":[80,90000]},
				{"category":"sponsor","actionType":"skip","segment":[90,80]}
			]},
			{"videoID":"someOther1","segments":[{"category":"sponsor","actionType":"skip","segment":[1,2]}]}
		]`))
	}))
	defer server.Close()
	old := sponsorAPIBase
	sponsorAPIBase = server.URL
	defer func() { sponsorAPIBase = old }()

	got, err := fetchSponsorSegments(context.Background(), videoID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 valid skip segments, got %d: %+v", len(got), got)
	}
	// Sorted by start: intro (0-5) then sponsor (10.5-20).
	if got[0].Category != "intro" || got[0].Start != 0 || got[0].End != 5 {
		t.Errorf("unexpected first segment: %+v", got[0])
	}
	if got[1].Category != "sponsor" || got[1].Start != 10.5 || got[1].End != 20 {
		t.Errorf("unexpected second segment: %+v", got[1])
	}
}

func TestFetchSponsorSegmentsNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	old := sponsorAPIBase
	sponsorAPIBase = server.URL
	defer func() { sponsorAPIBase = old }()

	if got, err := fetchSponsorSegments(context.Background(), "novideo0000"); got != nil || err != nil {
		t.Fatalf("expected nil without error for 404, got %+v %v", got, err)
	}
}

func TestSegmentCacheMemoizesAndExpires(t *testing.T) {
	var calls int32
	now := time.Unix(0, 0)
	cache := newSegmentCache(func(_ context.Context, videoID string) ([]sponsorSegment, error) {
		atomic.AddInt32(&calls, 1)
		return []sponsorSegment{{Start: 1, End: 2, Category: "sponsor"}}, nil
	})
	cache.now = func() time.Time { return now }

	cache.get(context.Background(), "vid")
	cache.get(context.Background(), "vid")
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected 1 fetch while cached, got %d", got)
	}
	now = now.Add(2 * time.Hour) // past the 1h TTL
	if cache.peek("vid") == nil {
		t.Fatal("expired segments must still be served until they are refreshed")
	}
	cache.get(context.Background(), "vid")
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected a re-fetch after expiry, got %d calls", got)
	}
}

func TestSegmentCacheHasDistinguishesEmptyFromMissing(t *testing.T) {
	cache := newSegmentCache(func(_ context.Context, _ string) ([]sponsorSegment, error) { return nil, nil })
	if cache.has("vid") {
		t.Fatal("expected has=false before any lookup")
	}
	cache.get(context.Background(), "vid") // caches an empty result
	if !cache.has("vid") {
		t.Fatal("expected has=true for a cached empty result")
	}
	if cache.peek("vid") != nil {
		t.Fatal("expected peek=nil for a cached empty result")
	}
}

func TestSegmentCacheEvictsOldest(t *testing.T) {
	cache := newSegmentCache(func(_ context.Context, _ string) ([]sponsorSegment, error) { return nil, nil })
	cache.max = 2
	cache.get(context.Background(), "a")
	cache.get(context.Background(), "b")
	cache.get(context.Background(), "c")
	if _, ok := cache.entries["a"]; ok {
		t.Error("expected oldest entry 'a' to be evicted")
	}
	if len(cache.entries) != 2 {
		t.Errorf("expected cache to hold 2 entries, got %d", len(cache.entries))
	}
}

func TestSegmentCacheCoalescesConcurrentFetches(t *testing.T) {
	var calls int32
	started := make(chan struct{})
	release := make(chan struct{})
	cache := newSegmentCache(func(_ context.Context, _ string) ([]sponsorSegment, error) {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(started)
		}
		<-release
		return []sponsorSegment{{Start: 1, End: 2, Category: "sponsor"}}, nil
	})

	var wg sync.WaitGroup
	results := make([][]sponsorSegment, 12)
	for i := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index], _ = cache.get(context.Background(), "same-video")
		}(i)
	}
	<-started
	close(release)
	wg.Wait()

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("concurrent cache miss performed %d fetches, want 1", got)
	}
	for i, result := range results {
		if len(result) != 1 {
			t.Fatalf("result %d has %d segments, want 1", i, len(result))
		}
	}
}

func TestFetchSponsorSegmentsReportsFailuresAsErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
	}{
		{"rate limited", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }},
		{"outage", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }},
		{"broken body", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[{"videoID":`)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.h)
			defer server.Close()
			old := sponsorAPIBase
			sponsorAPIBase = server.URL
			defer func() { sponsorAPIBase = old }()
			if got, err := fetchSponsorSegments(context.Background(), "dQw4w9WgXcQ"); err == nil {
				t.Fatalf("expected an error, got %+v", got)
			}
		})
	}
}

func TestSegmentCacheRetriesFailuresAndKeepsKnownSegments(t *testing.T) {
	now := time.Unix(0, 0)
	fail := false
	var calls int32
	cache := newSegmentCache(func(context.Context, string) ([]sponsorSegment, error) {
		atomic.AddInt32(&calls, 1)
		if fail {
			return nil, errSponsorBlockStatus
		}
		return []sponsorSegment{{Start: 1, End: 2, Category: "sponsor"}}, nil
	})
	cache.now = func() time.Time { return now }

	// A failure is not cached as "no segments": the next get fetches again, and a
	// join within failTTL does not (has=true).
	fail = true
	if _, ok := cache.get(context.Background(), "vid"); ok {
		t.Fatal("failed lookup reported ok")
	}
	if !cache.has("vid") {
		t.Fatal("a fresh failure should throttle join-triggered lookups")
	}
	now = now.Add(cache.failTTL + time.Second)
	if cache.has("vid") {
		t.Fatal("a failure must expire quickly")
	}
	fail = false
	if segments, ok := cache.get(context.Background(), "vid"); !ok || len(segments) != 1 {
		t.Fatalf("retry did not recover: %+v %v", segments, ok)
	}
	// Once known, a later failed refresh keeps serving the known segments.
	now = now.Add(2 * time.Hour)
	fail = true
	if segments, ok := cache.get(context.Background(), "vid"); ok || len(segments) != 1 {
		t.Fatalf("failed refresh dropped known segments: %+v %v", segments, ok)
	}
	if len(cache.peek("vid")) != 1 {
		t.Fatal("peek lost known segments after a failed refresh")
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("expected 3 fetches, got %d", got)
	}
}

func TestSegmentCacheEmptyResultExpiresSooner(t *testing.T) {
	now := time.Unix(0, 0)
	cache := newSegmentCache(func(context.Context, string) ([]sponsorSegment, error) { return nil, nil })
	cache.now = func() time.Time { return now }
	cache.get(context.Background(), "vid")
	now = now.Add(cache.emptyTTL + time.Second)
	if cache.has("vid") {
		t.Fatal("an empty result should be re-checked before the full TTL")
	}
}

func TestSponsorSkipIsServerValidatedForEveryViewer(t *testing.T) {
	a := testApp(t)
	a.segments = newSegmentCache(func(context.Context, string) ([]sponsorSegment, error) { return nil, nil })
	a.segments.entries["jNQXAC9IVRw"] = segmentCacheEntry{
		segments: []sponsorSegment{{Start: 9, End: 15, Category: "sponsor"}, {Start: 30, End: 40, Category: "preview"}},
		expires:  time.Now().Add(time.Hour),
	}
	ownerCookie, owner := exchange(t, a, "123e4567-e89b-42d3-a456-426614174041", strings.Repeat("s", 43))
	w := httptest.NewRecorder()
	a.requireAuth(a.createRoom)(w, authed("POST", "/api/rooms", nil, ownerCookie, owner.CSRF))
	var created map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	room := created["id"]
	cueTestMedia(t, a, room)
	_, viewer := exchange(t, a, "123e4567-e89b-42d3-a456-426614174042", strings.Repeat("t", 43))
	if _, err := a.joinAndSnapshot(t.Context(), room, viewer); err != nil {
		t.Fatal(err)
	}
	// The viewer may not seek at all.
	if _, err := a.db.Exec("INSERT INTO room_permissions(room_id,identity_id,permission,allowed,updated_by_identity_id) VALUES(?,?,?,0,?)", room, viewer.IdentityID, "playback.seek", owner.IdentityID); err != nil {
		t.Fatal(err)
	}
	playAt := func(position float64, status string) {
		t.Helper()
		if _, err := a.db.Exec("UPDATE playback_states SET status=?,position_seconds=?,updated_at=strftime('%Y-%m-%d %H:%M:%f','now') WHERE room_id=?", status, position, room); err != nil {
			t.Fatal(err)
		}
	}
	skip := func(start, end float64) (snapshot, error) {
		t.Helper()
		s, err := a.snapshot(t.Context(), room, viewer.IdentityID)
		if err != nil {
			t.Fatal(err)
		}
		rev := s.Playback.Revision
		payload, _ := json.Marshal(map[string]float64{"start": start, "end": end})
		return a.applyCommand(t.Context(), room, viewer, command{Type: "player.sponsor_skip", ExpectedRevision: s.Revision, ExpectedPlaybackRevision: &rev, Payload: payload})
	}

	playAt(10, "playing")
	s, _ := a.snapshot(t.Context(), room, viewer.IdentityID)
	rev := s.Playback.Revision
	if _, err := a.applyCommand(t.Context(), room, viewer, command{Type: "player.seek", ExpectedRevision: s.Revision, ExpectedPlaybackRevision: &rev, Payload: json.RawMessage(`{"position":15}`)}); err != errDenied {
		t.Fatalf("viewer without seek permission could seek: %v", err)
	}
	for _, bad := range [][2]float64{{9, 20}, {20, 25}, {30, 40}} {
		if _, err := skip(bad[0], bad[1]); err != errStale {
			t.Fatalf("unknown or non-skipped segment %v accepted: %v", bad, err)
		}
	}
	playAt(10, "paused")
	if _, err := skip(9, 15); err != errStale {
		t.Fatalf("skip while paused accepted: %v", err)
	}
	playAt(10, "playing")
	got, err := skip(9, 15)
	if err != nil {
		t.Fatalf("valid sponsor skip rejected: %v", err)
	}
	if got.Playback.Position < 15 || got.Playback.Position > 16 {
		t.Fatalf("skip landed at %.2f, want the segment end", got.Playback.Position)
	}
	if _, err := skip(9, 15); err != errStale {
		t.Fatalf("a second report after the skip must be stale: %v", err)
	}
	playAt(2, "playing")
	if _, err := skip(9, 15); err != errStale {
		t.Fatalf("skip far before the segment accepted: %v", err)
	}
}

func TestMergedSponsorEndAndOverlappingSkip(t *testing.T) {
	segments := []sponsorSegment{
		{Start: 10, End: 20, Category: "intro"},
		{Start: 19.5, End: 30, Category: "sponsor"},
		{Start: 30.4, End: 40, Category: "selfpromo"},
		{Start: 42, End: 50, Category: "sponsor"}, // gap > 0.5s: separate
		{Start: 39, End: 60, Category: "preview"}, // not in sponsorSkipCategories
	}
	if end := mergedSponsorEnd(segments, segments[0]); end != 40 {
		t.Fatalf("mergedSponsorEnd=%v, want 40", end)
	}

	a := testApp(t)
	a.segments = newSegmentCache(func(context.Context, string) ([]sponsorSegment, error) { return nil, nil })
	a.segments.entries["jNQXAC9IVRw"] = segmentCacheEntry{
		segments: segments,
		expires:  time.Now().Add(time.Hour),
	}
	ownerCookie, owner := exchange(t, a, "123e4567-e89b-42d3-a456-426614174043", strings.Repeat("u", 43))
	w := httptest.NewRecorder()
	a.requireAuth(a.createRoom)(w, authed("POST", "/api/rooms", nil, ownerCookie, owner.CSRF))
	var created map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	room := created["id"]
	cueTestMedia(t, a, room)
	if _, err := a.db.Exec("UPDATE playback_states SET status='playing',position_seconds=10,updated_at=strftime('%Y-%m-%d %H:%M:%f','now') WHERE room_id=?", room); err != nil {
		t.Fatal(err)
	}
	s, err := a.snapshot(t.Context(), room, owner.IdentityID)
	if err != nil {
		t.Fatal(err)
	}
	rev := s.Playback.Revision
	got, err := a.applyCommand(t.Context(), room, owner, command{
		Type:                     "player.sponsor_skip",
		ExpectedRevision:         s.Revision,
		ExpectedPlaybackRevision: &rev,
		Payload:                  json.RawMessage(`{"start":10,"end":20}`),
	})
	if err != nil {
		t.Fatalf("overlapping skip failed: %v", err)
	}
	if got.Playback.Position < 40 || got.Playback.Position > 41 {
		t.Fatalf("overlapping skip landed at %.2f, want ~40", got.Playback.Position)
	}
}

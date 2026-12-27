package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimitKeyGroupsIPv6ByPrefix64(t *testing.T) {
	a := rateLimitKey("2001:db8:abcd:0001::1")
	b := rateLimitKey("2001:db8:abcd:0001:ffff:ffff:ffff:9999")
	c := rateLimitKey("2001:db8:abcd:0002::1")
	if a != b {
		t.Fatalf("same /64 mapped to different keys: %q vs %q", a, b)
	}
	if a == c {
		t.Fatalf("different /64 mapped to same key: %q", a)
	}
	if got := rateLimitKey("203.0.113.5"); got != "203.0.113.5" {
		t.Fatalf("IPv4 key=%q, want 203.0.113.5", got)
	}
}

func TestRateLimiterOverflowEvictsOnlyExcess(t *testing.T) {
	limiter := newRateLimiter(2, time.Minute, nil)
	now := time.Now()
	for i := 0; i < 10000; i++ {
		limiter.entries[fmt.Sprintf("10.0.%d.%d", i/256, i%256)] = rateEntry{
			count: 2,
			reset: now.Add(time.Minute),
		}
	}
	handler := limiter.wrap(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/accounts/login", nil)
	req.RemoteAddr = "198.51.100.7:12345"
	res := httptest.NewRecorder()
	handler(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("first request from new IP got %d, want 200", res.Code)
	}
	limiter.mu.Lock()
	remaining := len(limiter.entries)
	limiter.mu.Unlock()
	if remaining < 9999 || remaining > 10000 {
		t.Fatalf("overflow wiped buckets: remaining=%d, want 10000", remaining)
	}
}

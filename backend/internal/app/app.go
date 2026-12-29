package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Shik3i/KoalaParty/backend/internal/database"
)

type application struct {
	db             *sql.DB
	hub            *hub
	logger         *slog.Logger
	metrics        *runtimeMetrics
	cookieSecure   bool
	trustedOrigins map[string]bool
	youtube        *youtubeAPI
	trustedProxies []*net.IPNet

	// fetchTitle resolves a human-readable YouTube title for a video ID. It is
	// nil when metadata lookups are disabled (and in tests) so the command path
	// makes no outbound requests.
	fetchTitle func(ctx context.Context, videoID string) string

	// segments caches SponsorBlock skip segments per video. It is nil when
	// SponsorBlock is disabled (and in tests) so no outbound requests are made.
	// Segment data is CC BY-NC-SA 4.0 and requires attribution when shown.
	segments *segmentCache
	bgCtx    context.Context

	mu                sync.RWMutex
	settingsUpdateMu  sync.Mutex
	sessionTTL        time.Duration
	activityMaxAge    time.Duration
	activityMaxEvents int
	roomMaxIdle       time.Duration
	publicRooms       bool
	settingOverrides  map[string]bool
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func Healthcheck() error {
	c := http.Client{Timeout: 2 * time.Second}
	addr := env("KOALAPARTY_ADDR", ":8080")
	host, port, err := net.SplitHostPort(addr)
	if err == nil {
		if host == "" || host == "0.0.0.0" {
			addr = net.JoinHostPort("127.0.0.1", port)
		} else if host == "::" {
			addr = net.JoinHostPort("::1", port)
		}
	}
	r, e := c.Get("http://" + addr + "/api/health")
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("health returned %s", r.Status)
	}
	return nil
}

func Run() error {
	cfg, e := loadConfig()
	if e != nil {
		return fmt.Errorf("configuration: %w", e)
	}
	db, e := database.Open(cfg.dbPath)
	if e != nil {
		return e
	}
	defer db.Close()
	logger := newLogger()
	metrics := newRuntimeMetrics()
	maintenanceCtx, cancelMaintenance := context.WithCancel(context.Background())
	defer cancelMaintenance()
	a := &application{db: db, hub: newHub(metrics), logger: logger, metrics: metrics, bgCtx: maintenanceCtx, sessionTTL: cfg.sessionTTL, cookieSecure: cfg.cookieSecure, trustedOrigins: cfg.trustedOrigins, trustedProxies: cfg.trustedProxies, activityMaxAge: cfg.activityMaxAge, activityMaxEvents: cfg.activityMaxEvents, roomMaxIdle: cfg.roomMaxIdle, publicRooms: cfg.publicRooms, settingOverrides: cfg.settingOverrides}
	if cfg.youtubeMetadata {
		a.fetchTitle = fetchYouTubeTitle
	}
	a.youtube = newYouTubeAPI(cfg.youtubeAPIKey)
	if cfg.sponsorBlock {
		a.segments = newSegmentCache(fetchSponsorSegments)
	}
	if err := a.loadSettingsFromDB(); err != nil {
		return fmt.Errorf("load db settings: %w", err)
	}
	mux := http.NewServeMux()
	shutdownRequested := make(chan struct{}, 1)
	identityLimiter := newRateLimiter(60, time.Minute, a.trustedProxies)
	loginLimiter := newRateLimiter(20, time.Minute, a.trustedProxies)
	commandLimiter := newRateLimiter(180, time.Minute, a.trustedProxies)
	registrationLimit := 5
	roomCreationLimit := 30
	e2eMode := cfg.e2e
	if e2eMode {
		registrationLimit = 100
		roomCreationLimit = 100
	}
	registrationLimiter := newRateLimiter(registrationLimit, time.Hour, a.trustedProxies)
	roomCreationLimiter := newRateLimiter(roomCreationLimit, time.Hour, a.trustedProxies)
	reportLimiter := newRateLimiter(20, time.Hour, a.trustedProxies)
	accountSensitiveLimiter := newRateLimiter(10, time.Minute, a.trustedProxies)
	socialLimiter := newRateLimiter(30, time.Minute, a.trustedProxies)
	roomReadLimiter := newRateLimiter(120, time.Minute, a.trustedProxies)
	wsLimiter := newRateLimiter(60, time.Minute, a.trustedProxies)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		info := CurrentBuildInformation()
		writeJSON(w, 200, map[string]string{"status": "ok", "version": info.Version})
	})
	// Clock probe for client-side latency and clock-offset estimation.
	mux.HandleFunc("GET /api/time", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]int64{"now": time.Now().UnixMilli()})
	})
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, CurrentBuildInformation()) })
	mux.HandleFunc("GET /api/ready", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if e := db.PingContext(pingCtx); e != nil {
			problem(w, 503, "not_ready", "Database unavailable.")
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ready"})
	})
	if e2eMode {
		mux.HandleFunc("POST /api/e2e/shutdown", func(w http.ResponseWriter, _ *http.Request) {
			select {
			case shutdownRequested <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	mux.HandleFunc("POST /api/identity/exchange", identityLimiter.wrap(a.sessionBootstrap(a.exchangeIdentity)))
	mux.HandleFunc("GET /api/me", a.me)
	mux.HandleFunc("POST /api/accounts/register", registrationLimiter.wrap(a.requireAuth(a.register)))
	mux.HandleFunc("POST /api/accounts/login", loginLimiter.wrap(a.sessionBootstrap(a.login)))
	mux.HandleFunc("POST /api/accounts/logout", a.requireAuth(a.logout))
	mux.HandleFunc("PATCH /api/account/profile", a.requireAuth(a.accountProfile))
	mux.HandleFunc("POST /api/account/password", accountSensitiveLimiter.wrap(a.requireAuth(a.accountPassword)))
	mux.HandleFunc("GET /api/account/sessions", a.requireAuth(a.accountSessions))
	mux.HandleFunc("DELETE /api/account/sessions", a.requireAuth(a.accountSessions))
	mux.HandleFunc("DELETE /api/account/sessions/{sessionId}", a.requireAuth(a.revokeSession))
	mux.HandleFunc("DELETE /api/account", accountSensitiveLimiter.wrap(a.requireAuth(a.deleteOwnAccount)))
	mux.HandleFunc("GET /api/friends", a.requireAuth(a.friends))
	mux.HandleFunc("POST /api/friends", socialLimiter.wrap(a.requireAuth(a.friends)))
	mux.HandleFunc("POST /api/friends/{username}/{action}", socialLimiter.wrap(a.requireAuth(a.friendAction)))
	mux.HandleFunc("POST /api/rooms", roomCreationLimiter.wrap(a.requireAuth(a.createRoom)))
	mux.HandleFunc("GET /api/rooms", a.requireAuth(a.myRooms))
	mux.HandleFunc("POST /api/rooms/previews", a.requireAuth(a.roomPreviews))
	mux.HandleFunc("GET /api/rooms/{roomId}", roomReadLimiter.wrap(a.requireAuth(a.roomSnapshot)))
	mux.HandleFunc("DELETE /api/rooms/{roomId}", a.requireAuth(a.deleteRoom))
	mux.HandleFunc("DELETE /api/rooms/{roomId}/membership", a.requireAuth(a.leaveRoom))
	mux.HandleFunc("GET /api/rooms/{roomId}/invites", a.requireAuth(a.roomInvites))
	mux.HandleFunc("POST /api/rooms/{roomId}/invites", socialLimiter.wrap(a.requireAuth(a.roomInvites)))
	mux.HandleFunc("DELETE /api/rooms/{roomId}/invites/{username}", a.requireAuth(a.revokeInvite))
	mux.HandleFunc("POST /api/rooms/{roomId}/commands", commandLimiter.wrap(a.requireAuth(a.roomCommand)))
	mux.HandleFunc("GET /api/rooms/{roomId}/ws", wsLimiter.wrap(a.requireAuth(a.websocket)))
	mux.HandleFunc("POST /api/rooms/{roomId}/reports", reportLimiter.wrap(a.requireAuth(a.report)))
	discoverLimiter := newRateLimiter(60, time.Minute, a.trustedProxies)
	mux.HandleFunc("GET /api/discover", discoverLimiter.wrap(a.discover))
	slugLimiter := newRateLimiter(60, time.Minute, a.trustedProxies)
	mux.HandleFunc("GET /api/room-links/{slug}", slugLimiter.wrap(a.roomBySlug))
	mux.HandleFunc("GET /api/rooms/{roomId}/bans", a.requireAuth(a.roomBans))
	mux.HandleFunc("GET /api/account/queues", a.requireAuth(a.savedQueues))
	mux.HandleFunc("POST /api/account/queues", a.requireAuth(a.savedQueues))
	mux.HandleFunc("DELETE /api/account/queues/{queueId}", a.requireAuth(a.deleteSavedQueue))
	searchLimiter := newRateLimiter(40, time.Minute, a.trustedProxies)
	mux.HandleFunc("GET /api/youtube/search", searchLimiter.wrap(a.requireAuth(a.youtubeSearch)))
	mux.HandleFunc("GET /api/youtube/playlist", searchLimiter.wrap(a.requireAuth(a.youtubePlaylist)))
	mux.HandleFunc("GET /api/admin/stats", a.requireAdmin(a.adminStats))
	mux.HandleFunc("GET /api/admin/metrics", a.requireAdmin(a.adminMetrics))
	mux.HandleFunc("GET /api/admin/settings", a.requireAdmin(a.adminSettings))
	mux.HandleFunc("POST /api/admin/settings", a.requireAdmin(a.adminSettings))
	mux.HandleFunc("GET /api/admin/reports", a.requireAdmin(a.adminReports))
	mux.HandleFunc("POST /api/admin/reports/{reportId}/resolve", a.requireAdmin(a.resolveReport))
	mux.HandleFunc("POST /api/admin/reports/{reportId}/delist", a.requireAdmin(a.delistReport))
	webRoot := cfg.webRoot
	mux.Handle("/", spaHandler(webRoot, cfg.publicOrigin))
	go a.maintenanceLoop(maintenanceCtx)
	handler := requestLogging(logger, metrics, securityHeaders(mux, contentSecurityPolicy(webRoot), cfg.cookieSecure))
	srv := &http.Server{Addr: cfg.addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		select {
		case <-stop:
		case <-shutdownRequested:
		}
		cancelMaintenance()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	logger.Info("server started", "addr", srv.Addr, "version", Version, "commit", Commit)
	e = srv.ListenAndServe()
	if e == http.ErrServerClosed {
		logger.Info("server stopped")
		return nil
	}
	return e
}
func (a *application) originAllowed(o string) bool { return o != "" && a.trustedOrigins[o] }
func (a *application) sessionBootstrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
		if contentType != "application/json" {
			problem(w, http.StatusUnsupportedMediaType, "content_type_required", "Content-Type must be application/json.")
			return
		}
		if site := strings.ToLower(r.Header.Get("Sec-Fetch-Site")); site == "cross-site" {
			problem(w, http.StatusForbidden, "origin_denied", "Cross-site session requests are not allowed.")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !a.originAllowed(origin) {
			problem(w, http.StatusForbidden, "origin_denied", "Session request origin is not trusted.")
			return
		}
		next(w, r)
	}
}

// Invite links are pasted into chat apps whose crawlers do not run JavaScript,
// so link-preview metadata lives in the static index.html. Its image URL must be
// absolute, and room links get an invitation instead of the generic tagline.
// Room contents are never disclosed in previews.
const (
	defaultPreviewTitle       = "KoalaParty — Watch YouTube together privately"
	defaultPreviewDescription = "Synchronized YouTube watch parties with a shared queue and chat — no accounts, ads, KoalaParty analytics, or fingerprinting."
	roomPreviewTitle          = "You're invited to a KoalaParty 🎉"
	roomPreviewDescription    = "Join the watch party: synchronized YouTube with friends, a shared queue and live chat. No account or install needed."
)

func renderIndex(body []byte, path, publicOrigin string) []byte {
	page := string(body)
	if publicOrigin != "" {
		page = strings.ReplaceAll(page, `content="/og-image.jpg"`, `content="`+publicOrigin+`/og-image.jpg"`)
	}
	if strings.HasPrefix(path, "/room/") || strings.HasPrefix(path, "/r/") {
		page = strings.ReplaceAll(page, `content="`+defaultPreviewTitle+`"`, `content="`+roomPreviewTitle+`"`)
		page = strings.ReplaceAll(page, `content="`+defaultPreviewDescription+`"`, `content="`+roomPreviewDescription+`"`)
	}
	return []byte(page)
}

// staticName maps a URL path to a slash-separated name inside the web root.
// Lookups go through an fs.FS rooted there, which rejects anything that could
// leave it, so no request can reach files elsewhere.
func staticName(urlPath string) (string, bool) {
	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if name == "" {
		name = "."
	}
	return name, fs.ValidPath(name)
}

func spaHandler(root, publicOrigin string) http.Handler {
	files := http.FileServer(http.Dir(root))
	site := os.DirFS(root)
	cachedIndex, indexErr := os.ReadFile(filepath.Join(root, "index.html"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			problem(w, 404, "not_found", "API route was not found.")
			return
		}
		name, valid := staticName(r.URL.Path)
		if !valid {
			name = "."
		}
		if info, e := fs.Stat(site, name); valid && e == nil && !info.IsDir() {
			switch {
			case strings.HasPrefix(r.URL.Path, "/_app/immutable/"):
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case strings.HasPrefix(r.URL.Path, "/icons/"):
				w.Header().Set("Cache-Control", "public, max-age=604800")
			default:
				w.Header().Set("Cache-Control", "no-cache")
			}
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		if indexErr == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(renderIndex(cachedIndex, r.URL.Path, publicOrigin))
			return
		}
		if body, e := os.ReadFile(filepath.Join(root, "index.html")); e == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(renderIndex(body, r.URL.Path, publicOrigin))
			return
		}
		clone := r.Clone(r.Context())
		clone.URL.Path = "/"
		files.ServeHTTP(w, clone)
	})
}
func contentSecurityPolicy(root string) string {
	scriptSrc := "'self' https://www.youtube.com https://www.youtube-nocookie.com"
	if body, e := os.ReadFile(filepath.Join(root, "index.html")); e == nil {
		re := regexp.MustCompile(`(?s)<script[^>]*>(.*?)</script>`)
		for _, match := range re.FindAllSubmatch(body, -1) {
			if len(match[1]) > 0 {
				sum := sha256.Sum256(match[1])
				scriptSrc += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
			}
		}
	}
	return "default-src 'self'; script-src " + scriptSrc + "; frame-src https://www.youtube-nocookie.com; img-src 'self' data: https://i.ytimg.com; connect-src 'self' https://www.youtube.com; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'"
}
func securityHeaders(next http.Handler, csp string, hsts bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", `camera=(), microphone=(), geolocation=(), payment=(), usb=(), autoplay=(self "https://www.youtube-nocookie.com")`)
		w.Header().Set("Content-Security-Policy", csp)
		if hsts {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *application) requireAdmin(next func(http.ResponseWriter, *http.Request, principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, e := a.authenticate(r)
		if e != nil {
			problem(w, 401, "authentication_required", "Establish an identity first.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(p.CSRF)) != 1 {
			problem(w, 403, "csrf_failed", "CSRF token is missing or invalid.")
			return
		}
		if p.AccountID == "" {
			problem(w, 403, "admin_required", "Administrator privileges required.")
			return
		}
		var isAdmin int
		err := a.db.QueryRow("SELECT is_admin FROM accounts WHERE id=?", p.AccountID).Scan(&isAdmin)
		if err != nil || isAdmin != 1 {
			problem(w, 403, "admin_required", "Administrator privileges required.")
			return
		}
		next(w, r, p)
	}
}

func (a *application) getSessionTTL() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionTTL
}

func (a *application) setSessionTTL(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sessionTTL = d
}

func (a *application) getActivityMaxAge() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.activityMaxAge
}

func (a *application) setActivityMaxAge(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.activityMaxAge = d
}

func (a *application) getActivityMaxEvents() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.activityMaxEvents
}

func (a *application) setActivityMaxEvents(n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.activityMaxEvents = n
}

func (a *application) getRoomMaxIdle() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.roomMaxIdle
}

func (a *application) setRoomMaxIdle(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.roomMaxIdle = d
}

func (a *application) getPublicRooms() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.publicRooms
}

func (a *application) setPublicRooms(b bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.publicRooms = b
}

func (a *application) loadSettingsFromDB() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	rows, err := a.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var key, val string
		if err := rows.Scan(&key, &val); err != nil {
			return err
		}
		if a.settingOverrides[key] {
			continue
		}
		switch key {
		case "session_ttl":
			d, err := time.ParseDuration(val)
			if err == nil {
				a.sessionTTL = d
			}
		case "activity_max_age":
			d, err := time.ParseDuration(val)
			if err == nil {
				a.activityMaxAge = d
			}
		case "activity_max_events":
			n, err := strconv.Atoi(val)
			if err == nil {
				a.activityMaxEvents = n
			}
		case "room_max_idle":
			d, err := time.ParseDuration(val)
			if err == nil {
				a.roomMaxIdle = d
			}
		case "public_rooms":
			b, err := strconv.ParseBool(val)
			if err == nil {
				a.publicRooms = b
			}
		}
	}
	return rows.Err()
}

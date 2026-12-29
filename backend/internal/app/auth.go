package app

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

type principal struct {
	IdentityID     string    `json:"identityId"`
	AccountID      string    `json:"accountId,omitempty"`
	DisplayName    string    `json:"displayName"`
	CSRF           string    `json:"csrfToken"`
	IsAdmin        bool      `json:"isAdmin,omitempty"`
	SessionHash    string    `json:"-"`
	SessionExpires time.Time `json:"-"`
}
type identityRequest struct {
	ID          string `json:"id"`
	Secret      string `json:"secret"`
	DisplayName string `json:"displayName"`
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func tokenHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// Bounded semaphore prevents concurrent Argon2id calls (64 MiB each) from exhausting memory.
var argon2Sem = make(chan struct{}, 4)

func argon2IDKey(secret, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	argon2Sem <- struct{}{}
	defer func() { <-argon2Sem }()
	return argon2.IDKey(secret, salt, time, memory, threads, keyLen)
}

func hashArgon2(secret string, time uint32) (string, error) {
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return "", e
	}
	h := argon2IDKey([]byte(secret), salt, time, 64*1024, 4, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=%d,p=4$%s$%s", time, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(h)), nil
}

func verifyArgon2(encoded, secret string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, e := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); e != nil {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[4])
	if e != nil {
		return false
	}
	expected, e := base64.RawStdEncoding.DecodeString(parts[5])
	if e != nil {
		return false
	}
	actual := argon2IDKey([]byte(secret), salt, t, m, p, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

var errInvalidSecret = errors.New("secret must be 32 to 256 characters")

func hashSecret(secret string) (string, error) {
	if len(secret) < 32 || len(secret) > 256 {
		return "", errInvalidSecret
	}
	return hashArgon2(secret, 1)
}
func verifySecret(encoded, secret string) bool { return verifyArgon2(encoded, secret) }

func (a *application) exchangeIdentity(w http.ResponseWriter, r *http.Request) {
	var in identityRequest
	if !decode(w, r, &in) {
		return
	}
	in.DisplayName = cleanName(in.DisplayName)
	nameLength := utf8.RuneCountInString(in.DisplayName)
	if !uuidPattern.MatchString(in.ID) || nameLength < 1 || nameLength > 32 {
		problem(w, 400, "invalid_identity", "Invalid identity fields.")
		return
	}
	var stored string
	var linkedAccount sql.NullString
	err := a.db.QueryRow("SELECT secret_hash,account_id FROM identities WHERE id=?", in.ID).Scan(&stored, &linkedAccount)
	if errors.Is(err, sql.ErrNoRows) {
		stored, err = hashSecret(in.Secret)
		if errors.Is(err, errInvalidSecret) {
			problem(w, 400, "invalid_identity", "Invalid identity secret.")
			return
		}
		if err == nil {
			_, err = a.db.Exec("INSERT OR IGNORE INTO identities(id,secret_hash,display_name,avatar_seed) VALUES(?,?,?,?)", in.ID, stored, in.DisplayName, in.ID[:8])
			if err == nil {
				if reErr := a.db.QueryRow("SELECT secret_hash,account_id FROM identities WHERE id=?", in.ID).Scan(&stored, &linkedAccount); reErr == nil && !verifySecret(stored, in.Secret) {
					problem(w, 401, "invalid_secret", "Identity secret was rejected.")
					return
				} else if reErr != nil {
					err = reErr
				}
			}
		}
	} else if err == nil && !verifySecret(stored, in.Secret) {
		problem(w, 401, "invalid_secret", "Identity secret was rejected.")
		return
	}
	if err != nil {
		problem(w, 500, "identity_failed", "Could not establish identity.")
		return
	}
	if linkedAccount.Valid {
		_, _ = a.db.Exec("UPDATE identities SET last_seen_at=CURRENT_TIMESTAMP WHERE id=?", in.ID)
	} else {
		_, _ = a.db.Exec("UPDATE identities SET display_name=?,last_seen_at=CURRENT_TIMESTAMP WHERE id=?", in.DisplayName, in.ID)
	}
	if current, authErr := a.authenticate(r); authErr == nil && current.IdentityID == in.ID {
		writeJSON(w, 200, current)
		return
	}
	if linkedAccount.Valid {
		problem(w, http.StatusUnauthorized, "account_login_required", "Log in to restore this account on this device.")
		return
	}
	a.issueSession(w, r, in.ID)
}

func (a *application) issueSession(w http.ResponseWriter, r *http.Request, identityID string) {
	p, err := a.principalByIdentity(identityID)
	if err != nil {
		problem(w, 500, "session_failed", "Could not create session.")
		return
	}
	token, err := randomToken(32)
	if err != nil {
		problem(w, 500, "session_failed", "Could not create session.")
		return
	}
	csrf, err := randomToken(24)
	if err != nil {
		problem(w, 500, "session_failed", "Could not create session.")
		return
	}
	expires := time.Now().Add(a.getSessionTTL())
	_, err = a.db.Exec("INSERT INTO sessions(token_hash,identity_id,csrf_token,expires_at) VALUES(?,?,?,?)", tokenHash(token), identityID, csrf, expires.UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		problem(w, 500, "session_failed", "Could not create session.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: a.sessionCookieName(), Value: token, Path: "/", HttpOnly: true, Secure: a.cookieSecure, SameSite: http.SameSiteLaxMode, Expires: expires})
	p.CSRF = csrf
	writeJSON(w, 200, p)
}
func (a *application) principalByIdentity(id string) (principal, error) {
	var p principal
	var account sql.NullString
	err := a.db.QueryRow("SELECT id,account_id,display_name FROM identities WHERE id=?", id).Scan(&p.IdentityID, &account, &p.DisplayName)
	if account.Valid {
		p.AccountID = account.String
		var isAdmin int
		_ = a.db.QueryRow("SELECT is_admin FROM accounts WHERE id=?", p.AccountID).Scan(&isAdmin)
		p.IsAdmin = isAdmin == 1
	}
	return p, err
}
func (a *application) authenticate(r *http.Request) (principal, error) {
	c, e := r.Cookie(a.sessionCookieName())
	if e != nil {
		return principal{}, e
	}
	return a.principalBySessionHash(tokenHash(c.Value))
}
func (a *application) sessionCookieName() string {
	if a.cookieSecure {
		return "__Host-kp_session"
	}
	return "kp_session"
}
func (a *application) principalBySessionHash(sessionHash string) (principal, error) {
	var p principal
	var account sql.NullString
	var expires string
	e := a.db.QueryRow(`SELECT i.id,i.account_id,i.display_name,s.csrf_token,s.expires_at FROM sessions s JOIN identities i ON i.id=s.identity_id WHERE s.token_hash=? AND s.expires_at>CURRENT_TIMESTAMP`, sessionHash).Scan(&p.IdentityID, &account, &p.DisplayName, &p.CSRF, &expires)
	if e != nil {
		return principal{}, e
	}
	p.SessionHash = sessionHash
	p.SessionExpires, e = time.Parse("2006-01-02 15:04:05", expires)
	if e != nil {
		return principal{}, e
	}
	p.SessionExpires = p.SessionExpires.UTC()
	if account.Valid {
		p.AccountID = account.String
		var isAdmin int
		_ = a.db.QueryRow("SELECT is_admin FROM accounts WHERE id=?", p.AccountID).Scan(&isAdmin)
		p.IsAdmin = isAdmin == 1
	}
	return p, e
}
func (a *application) requireAuth(next func(http.ResponseWriter, *http.Request, principal)) http.HandlerFunc {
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
		next(w, r, p)
	}
}

// me reports the current principal, or 204 when no session exists yet. Using a
// 2xx for the anonymous case keeps first-visit probes out of the browser's
// error console (unlike a 401).
func (a *application) me(w http.ResponseWriter, r *http.Request) {
	p, e := a.authenticate(r)
	if e != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, 200, p)
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		problem(w, 400, "invalid_json", "Invalid request body.")
		return false
	}
	if e := d.Decode(&struct{}{}); !errors.Is(e, io.EOF) {
		problem(w, 400, "invalid_json", "Request body must contain one JSON object.")
		return false
	}
	return true
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

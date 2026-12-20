// Package auth implements PostgreSQL-backed admin sessions, CSRF protection,
// and per-IP login rate limiting.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/fzrilsh/portfolio/internal/models"
)

const (
	SessionCookieName = "portfolio_admin_session"
	CSRFCookieName    = "portfolio_csrf"
	SessionTTL        = 7 * 24 * time.Hour
)

// SessionStore abstracts DB persistence for auth (implemented by *db.Store).
type SessionStore interface {
	GetAdminByUsername(ctx context.Context, username string) (models.AdminUser, error)
	CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error
	GetSession(ctx context.Context, tokenHash string) (models.AdminSession, error)
	DeleteSession(ctx context.Context, tokenHash string) error
}

// Manager handles admin authentication, sessions, CSRF, and rate limiting.
type Manager struct {
	store         SessionStore
	secret        []byte
	secureCookies bool
	limiter       *RateLimiter
}

// NewManager constructs an auth Manager.
func NewManager(store SessionStore, secret string, secureCookies bool) *Manager {
	return &Manager{
		store:         store,
		secret:        []byte(secret),
		secureCookies: secureCookies,
		limiter:       NewRateLimiter(10, 10*time.Minute),
	}
}

// Authenticate verifies credentials, checks rate limits, and creates a DB session.
func (m *Manager) Authenticate(ctx context.Context, ip, username, password string) (string, models.AdminUser, error) {
	if !m.limiter.Allow(ip) {
		return "", models.AdminUser{}, ErrRateLimited
	}
	user, err := m.store.GetAdminByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		m.limiter.RecordFailure(ip)
		return "", models.AdminUser{}, ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		m.limiter.RecordFailure(ip)
		return "", models.AdminUser{}, ErrInvalidCredentials
	}
	m.limiter.Reset(ip)

	rawToken, err := randomHex(32)
	if err != nil {
		return "", models.AdminUser{}, err
	}
	hash := HashToken(rawToken)
	if err := m.store.CreateSession(ctx, hash, user.ID, time.Now().UTC().Add(SessionTTL)); err != nil {
		return "", models.AdminUser{}, err
	}
	return rawToken, user, nil
}

// CurrentSession returns the active admin session from the request cookie, if valid.
func (m *Manager) CurrentSession(r *http.Request) (models.AdminSession, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return models.AdminSession{}, false
	}
	sess, err := m.store.GetSession(r.Context(), HashToken(c.Value))
	if err != nil {
		return models.AdminSession{}, false
	}
	return sess, true
}

// SetSessionCookie writes the HttpOnly session cookie.
func (m *Manager) SetSessionCookie(w http.ResponseWriter, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(SessionTTL.Seconds()),
	})
}

// ClearSession deletes the DB session (if present) and expires the cookie.
func (m *Manager) ClearSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		_ = m.store.DeleteSession(r.Context(), HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// EnsureCSRF returns an existing signed CSRF token from the cookie or mints a new one.
func (m *Manager) EnsureCSRF(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(CSRFCookieName); err == nil && m.validSignedToken(c.Value) {
		return c.Value
	}
	nonce, _ := randomHex(24)
	token := m.signToken(nonce)
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(SessionTTL.Seconds()),
	})
	return token
}

// ValidateCSRF checks that the submitted form/header token matches the signed CSRF cookie.
func (m *Manager) ValidateCSRF(r *http.Request) bool {
	c, err := r.Cookie(CSRFCookieName)
	if err != nil || !m.validSignedToken(c.Value) {
		return false
	}
	submitted := r.Header.Get("X-CSRF-Token")
	if submitted == "" {
		submitted = r.FormValue("csrf_token")
	}
	if submitted == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(submitted)) == 1
}

func (m *Manager) signToken(nonce string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(nonce))
	return nonce + "." + hex.EncodeToString(mac.Sum(nil))
}

func (m *Manager) validSignedToken(token string) bool {
	nonce, sigHex, ok := strings.Cut(token, ".")
	if !ok || nonce == "" || sigHex == "" {
		return false
	}
	expected := m.signToken(nonce)
	return subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}

// HashToken returns the SHA-256 hex digest of a session token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ClientIP extracts the caller IP from X-Forwarded-For / CF-Connecting-IP / RemoteAddr.
func ClientIP(r *http.Request) string {
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		return cf
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrRateLimited        = errors.New("too many failed login attempts; please try again later")
)

// RateLimiter tracks failed login attempts per IP over a sliding window.
type RateLimiter struct {
	mu          sync.Mutex
	maxAttempts int
	window      time.Duration
	now         func() time.Time
	attempts    map[string][]time.Time
}

// NewRateLimiter creates a per-IP sliding-window rate limiter.
func NewRateLimiter(maxAttempts int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		maxAttempts: maxAttempts,
		window:      window,
		now:         time.Now,
		attempts:    make(map[string][]time.Time),
	}
}

// Allow reports whether ip is currently below maxAttempts in the active window.
func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.pruneLocked(ip, rl.now())
	return len(rl.attempts[ip]) < rl.maxAttempts
}

// RecordFailure records a failed attempt for ip.
func (rl *RateLimiter) RecordFailure(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := rl.now()
	rl.pruneLocked(ip, now)
	rl.attempts[ip] = append(rl.attempts[ip], now)
}

// Reset clears recorded failures for ip on successful login.
func (rl *RateLimiter) Reset(ip string) {
	rl.mu.Lock()
	delete(rl.attempts, ip)
	rl.mu.Unlock()
}

func (rl *RateLimiter) pruneLocked(ip string, now time.Time) {
	cutoff := now.Add(-rl.window)
	list := rl.attempts[ip]
	idx := 0
	for idx < len(list) && list[idx].Before(cutoff) {
		idx++
	}
	if idx > 0 {
		list = append([]time.Time(nil), list[idx:]...)
	}
	if len(list) == 0 {
		delete(rl.attempts, ip)
		return
	}
	rl.attempts[ip] = list
}

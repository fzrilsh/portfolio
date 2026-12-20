package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/fzrilsh/portfolio/internal/models"
)

type memSessionStore struct {
	users    map[string]models.AdminUser
	sessions map[string]models.AdminSession
}

func newMemStore() *memSessionStore {
	hash, _ := bcrypt.GenerateFromPassword([]byte("s3cr3t!"), bcrypt.MinCost)
	return &memSessionStore{
		users: map[string]models.AdminUser{
			"admin": {ID: 1, Username: "admin", PasswordHash: string(hash)},
		},
		sessions: make(map[string]models.AdminSession),
	}
}

func (m *memSessionStore) GetAdminByUsername(_ context.Context, username string) (models.AdminUser, error) {
	u, ok := m.users[username]
	if !ok {
		return models.AdminUser{}, errors.New("not found")
	}
	return u, nil
}

func (m *memSessionStore) CreateSession(_ context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	m.sessions[tokenHash] = models.AdminSession{
		TokenHash: tokenHash,
		UserID:    userID,
		Username:  "admin",
		ExpiresAt: expiresAt,
	}
	return nil
}

func (m *memSessionStore) GetSession(_ context.Context, tokenHash string) (models.AdminSession, error) {
	s, ok := m.sessions[tokenHash]
	if !ok || time.Now().After(s.ExpiresAt) {
		return models.AdminSession{}, errors.New("not found")
	}
	return s, nil
}

func (m *memSessionStore) DeleteSession(_ context.Context, tokenHash string) error {
	delete(m.sessions, tokenHash)
	return nil
}

func TestAuthenticateAndSessionLifecycle(t *testing.T) {
	store := newMemStore()
	mgr := NewManager(store, "test-secret", true)

	tok, user, err := mgr.Authenticate(context.Background(), "1.2.3.4", "admin", "s3cr3t!")
	if err != nil {
		t.Fatalf("expected auth success: %v", err)
	}
	if user.Username != "admin" || tok == "" {
		t.Fatalf("unexpected result: %+v token=%q", user, tok)
	}

	rec := httptest.NewRecorder()
	mgr.SetSessionCookie(rec, tok)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", cookies)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.AddCookie(cookies[0])
	sess, ok := mgr.CurrentSession(req)
	if !ok || sess.Username != "admin" {
		t.Fatalf("expected active session, got ok=%v sess=%+v", ok, sess)
	}

	rec2 := httptest.NewRecorder()
	mgr.ClearSession(rec2, req)
	if _, ok := mgr.CurrentSession(req); ok {
		t.Fatal("expected session deleted after ClearSession")
	}
}

func TestRateLimiterBlocksAfterMaxAttempts(t *testing.T) {
	store := newMemStore()
	mgr := NewManager(store, "test-secret", false)

	for i := 0; i < 10; i++ {
		_, _, err := mgr.Authenticate(context.Background(), "9.9.9.9", "admin", "wrong")
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d expected ErrInvalidCredentials, got %v", i, err)
		}
	}
	_, _, err := mgr.Authenticate(context.Background(), "9.9.9.9", "admin", "s3cr3t!")
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited after 10 failures, got %v", err)
	}
}

func TestCSRFValidation(t *testing.T) {
	mgr := NewManager(newMemStore(), "csrf-secret", false)
	rec := httptest.NewRecorder()
	req0 := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	token := mgr.EnsureCSRF(rec, req0)
	csrfCookie := rec.Result().Cookies()[0]

	form := url.Values{"csrf_token": {token}}
	reqOK := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form.Encode()))
	reqOK.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqOK.AddCookie(csrfCookie)
	if !mgr.ValidateCSRF(reqOK) {
		t.Fatal("expected valid CSRF")
	}

	// Tampered token fails
	badForm := url.Values{"csrf_token": {"tampered"}}
	reqBad := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(badForm.Encode()))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBad.AddCookie(csrfCookie)
	if mgr.ValidateCSRF(reqBad) {
		t.Fatal("expected tampered CSRF token to fail")
	}

	// Header token also works (for fetch API)
	reqHdr := httptest.NewRequest(http.MethodPost, "/admin/preview", nil)
	reqHdr.Header.Set("X-CSRF-Token", token)
	reqHdr.AddCookie(csrfCookie)
	if !mgr.ValidateCSRF(reqHdr) {
		t.Fatal("expected X-CSRF-Token header to validate")
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gmakolo/tendi/internal/auth"
)

type memoryAuthStore struct {
	mu       sync.Mutex
	users    map[string]auth.User
	hashes   map[string]string
	sessions map[string]memorySession
}

type memorySession struct {
	userID    string
	expiresAt time.Time
}

func newMemoryAuthStore() *memoryAuthStore {
	return &memoryAuthStore{
		users:    make(map[string]auth.User),
		hashes:   make(map[string]string),
		sessions: make(map[string]memorySession),
	}
}

func (s *memoryAuthStore) CreateUser(_ context.Context, user auth.User, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[user.Email]; exists {
		return auth.ErrDuplicateEmail
	}
	s.users[user.Email] = user
	s.hashes[user.Email] = hash
	return nil
}

func (s *memoryAuthStore) FindUserByEmail(_ context.Context, email string) (auth.User, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[email]
	if !ok {
		return auth.User{}, "", auth.ErrNotFound
	}
	return user, s.hashes[email], nil
}

func (s *memoryAuthStore) CreateSession(_ context.Context, hash []byte, userID string, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[string(hash)] = memorySession{userID: userID, expiresAt: expiresAt}
	return nil
}

func (s *memoryAuthStore) FindUserBySession(_ context.Context, hash []byte, now time.Time) (auth.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[string(hash)]
	if !ok || !session.expiresAt.After(now) {
		return auth.User{}, auth.ErrNotFound
	}
	for _, user := range s.users {
		if user.ID == session.userID {
			return user, nil
		}
	}
	return auth.User{}, auth.ErrNotFound
}

func (s *memoryAuthStore) DeleteSession(_ context.Context, hash []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, string(hash))
	return nil
}

func newTestAuthHandler(secure bool) (http.Handler, *memoryAuthStore) {
	store := newMemoryAuthStore()
	mux := http.NewServeMux()
	registerAuthRoutes(mux, auth.NewService(store), secure)
	return mux, store
}

func requestJSON(handler http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if cookie != nil {
		request.AddCookie(cookie)
	}
	handler.ServeHTTP(recorder, request)
	return recorder
}

const validRegistration = `{"full_name":"Ada Example","email":"Ada@Example.com","password":"a-strong-password"}`

func TestAuthRegistration(t *testing.T) {
	handler, store := newTestAuthHandler(false)
	response := requestJSON(handler, http.MethodPost, "/auth/register", validRegistration, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("got status %d, body %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"email":"ada@example.com"`) || strings.Contains(response.Body.String(), "password") {
		t.Fatalf("response did not contain only normalized public user fields: %s", response.Body.String())
	}
	if store.hashes["ada@example.com"] == "a-strong-password" || store.hashes["ada@example.com"] == "" {
		t.Fatal("password was not stored as a hash")
	}

	duplicate := requestJSON(handler, http.MethodPost, "/auth/register", validRegistration, nil)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate registration got status %d, want %d", duplicate.Code, http.StatusConflict)
	}
}

func TestInvalidRegistrationData(t *testing.T) {
	handler, _ := newTestAuthHandler(false)
	cases := []string{
		`{}`,
		`{"full_name":"Ada","email":"not-an-email","password":"long-enough"}`,
		`{"full_name":"Ada","email":"ada@example.com","password":"short"}`,
		`{"full_name":"Ada","email":"ada@example.com","password":"long-enough","unknown":true}`,
	}
	for _, body := range cases {
		response := requestJSON(handler, http.MethodPost, "/auth/register", body, nil)
		if response.Code != http.StatusBadRequest {
			t.Errorf("body %s got status %d, want %d", body, response.Code, http.StatusBadRequest)
		}
	}
}

func TestLoginSetsSecureSessionCookieAndRejectsWrongPassword(t *testing.T) {
	handler, store := newTestAuthHandler(true)
	registered := requestJSON(handler, http.MethodPost, "/auth/register", validRegistration, nil)
	if registered.Code != http.StatusCreated {
		t.Fatalf("registration got status %d", registered.Code)
	}

	login := requestJSON(handler, http.MethodPost, "/auth/login", `{"email":"ADA@example.com","password":"a-strong-password"}`, nil)
	if login.Code != http.StatusOK {
		t.Fatalf("login got status %d, body %s", login.Code, login.Body.String())
	}
	if strings.Contains(login.Body.String(), "password") || strings.Contains(login.Body.String(), "tendi_session") {
		t.Fatalf("login exposed a secret: %s", login.Body.String())
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookieName || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Value == "" {
		t.Fatalf("login cookie has unexpected settings: %#v", cookies)
	}
	if len(store.sessions) != 1 {
		t.Fatalf("login stored %d sessions, want 1", len(store.sessions))
	}
	for tokenHash := range store.sessions {
		if len(tokenHash) != 32 || tokenHash == cookies[0].Value {
			t.Fatal("session storage must contain only a 32-byte hash of the cookie token")
		}
	}

	wrongPassword := requestJSON(handler, http.MethodPost, "/auth/login", `{"email":"ada@example.com","password":"incorrect-password"}`, nil)
	if wrongPassword.Code != http.StatusUnauthorized || strings.Contains(wrongPassword.Body.String(), "incorrect") {
		t.Fatalf("wrong password response was unexpected: status=%d body=%s", wrongPassword.Code, wrongPassword.Body.String())
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	handler, _ := newTestAuthHandler(false)
	requestJSON(handler, http.MethodPost, "/auth/register", validRegistration, nil)
	login := requestJSON(handler, http.MethodPost, "/auth/login", `{"email":"ada@example.com","password":"a-strong-password"}`, nil)
	cookie := login.Result().Cookies()[0]

	logout := requestJSON(handler, http.MethodPost, "/auth/logout", "", cookie)
	if logout.Code != http.StatusOK || !strings.Contains(logout.Body.String(), "Logged out") {
		t.Fatalf("logout response was unexpected: status=%d body=%s", logout.Code, logout.Body.String())
	}
	cleared := logout.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge >= 0 || cleared[0].Value != "" {
		t.Fatalf("logout cookie was not cleared: %#v", cleared)
	}

	me := requestJSON(handler, http.MethodGet, "/auth/me", "", cookie)
	if me.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session got status %d, want %d", me.Code, http.StatusUnauthorized)
	}
}

func TestCurrentUserRejectsUnauthenticatedInvalidAndExpiredSessions(t *testing.T) {
	handler, store := newTestAuthHandler(false)
	unauthenticated := requestJSON(handler, http.MethodGet, "/auth/me", "", nil)
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated request got status %d", unauthenticated.Code)
	}

	requestJSON(handler, http.MethodPost, "/auth/register", validRegistration, nil)
	login := requestJSON(handler, http.MethodPost, "/auth/login", `{"email":"ada@example.com","password":"a-strong-password"}`, nil)
	cookie := login.Result().Cookies()[0]
	me := requestJSON(handler, http.MethodGet, "/auth/me", "", cookie)
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), `"full_name":"Ada Example"`) {
		t.Fatalf("current user response was unexpected: status=%d body=%s", me.Code, me.Body.String())
	}

	store.mu.Lock()
	for tokenHash, session := range store.sessions {
		session.expiresAt = time.Now().Add(-time.Second)
		store.sessions[tokenHash] = session
	}
	store.mu.Unlock()
	expired := requestJSON(handler, http.MethodGet, "/auth/me", "", cookie)
	if expired.Code != http.StatusUnauthorized {
		t.Fatalf("expired session got status %d, want %d", expired.Code, http.StatusUnauthorized)
	}
	invalid := requestJSON(handler, http.MethodGet, "/auth/me", "", &http.Cookie{Name: sessionCookieName, Value: "not-a-session"})
	if invalid.Code != http.StatusUnauthorized {
		t.Fatalf("invalid session got status %d, want %d", invalid.Code, http.StatusUnauthorized)
	}
}

func TestAuthEndpointsReturnJSON(t *testing.T) {
	handler, _ := newTestAuthHandler(false)
	response := requestJSON(handler, http.MethodPost, "/auth/register", validRegistration, nil)
	var user map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &user); err != nil {
		t.Fatalf("response is not JSON: %v", err)
	}
}

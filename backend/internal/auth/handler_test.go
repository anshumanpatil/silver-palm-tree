package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type memoryStore struct {
	users    map[string]User
	sessions map[string]User
	fail     bool
}

func (s *memoryStore) CreateUser(_ context.Context, email, password string) (User, error) {
	if _, ok := s.users[email]; ok {
		return User{}, ErrDuplicateEmail
	}
	u := User{ID: int64(len(s.users) + 1), Email: email, Password: password}
	s.users[email] = u
	return u, nil
}
func (s *memoryStore) FindUser(_ context.Context, email string) (User, error) {
	if s.fail {
		return User{}, errors.New("database failure")
	}
	u, ok := s.users[email]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}
func (s *memoryStore) CreateSession(_ context.Context, id int64, hash []byte, _ time.Time) error {
	for _, u := range s.users {
		if u.ID == id {
			s.sessions[string(hash)] = u
			return nil
		}
	}
	return ErrNotFound
}
func (s *memoryStore) FindSession(_ context.Context, hash []byte, _ time.Time) (User, error) {
	u, ok := s.sessions[string(hash)]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}
func (s *memoryStore) DeleteSession(_ context.Context, hash []byte) error {
	delete(s.sessions, string(hash))
	return nil
}

func TestAuthenticationFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &memoryStore{users: make(map[string]User), sessions: make(map[string]User)}
	handler, err := NewHandler(store, slog.New(slog.NewTextHandler(io.Discard, nil)), true)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	handler.RegisterRoutes(router)
	call := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}
	credentials := `{"email":" USER@example.com ","password":"password123"}`
	reg := call("POST", "/api/auth/register", credentials, nil)
	if reg.Code != 201 {
		t.Fatalf("register: %d %s", reg.Code, reg.Body)
	}
	user := store.users["user@example.com"]
	if user.Password == "password123" || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte("password123")) != nil {
		t.Fatal("password was not hashed")
	}
	var output map[string]map[string]any
	if err := json.Unmarshal(reg.Body.Bytes(), &output); err != nil {
		t.Fatal(err)
	}
	if _, ok := output["user"]["password"]; ok {
		t.Fatal("password exposed")
	}
	cookie := reg.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe cookie")
	}
	if res := call("GET", "/api/auth/me", "", cookie); res.Code != 200 {
		t.Fatalf("me: %d", res.Code)
	}
	if res := call("POST", "/api/auth/register", credentials, nil); res.Code != 409 {
		t.Fatalf("duplicate: %d", res.Code)
	}
	if res := call("POST", "/api/auth/login", `{"email":"user@example.com","password":"incorrect"}`, nil); res.Code != 401 {
		t.Fatalf("bad password: %d", res.Code)
	}
	if res := call("POST", "/api/auth/login", `{"email":"missing@example.com","password":"incorrect"}`, nil); res.Code != 401 {
		t.Fatalf("missing user: %d", res.Code)
	}
	if res := call("POST", "/api/auth/logout", "", cookie); res.Code != 204 {
		t.Fatalf("logout: %d", res.Code)
	}
	if res := call("GET", "/api/auth/me", "", cookie); res.Code != 401 {
		t.Fatalf("revoked session: %d", res.Code)
	}
	if res := call("POST", "/api/auth/login", credentials, nil); res.Code != 200 {
		t.Fatalf("login: %d", res.Code)
	}
	store.fail = true
	if res := call("POST", "/api/auth/login", credentials, nil); res.Code != 500 {
		t.Fatalf("database error: %d", res.Code)
	}
}

func TestAuthenticationRejectsInvalidInputAndCrossOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, err := NewHandler(&memoryStore{users: make(map[string]User), sessions: make(map[string]User)}, slog.New(slog.NewTextHandler(io.Discard, nil)), false)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	handler.RegisterRoutes(router)
	for _, body := range []string{`{"email":"bad","password":"password"}`, `{"email":"a@example.com","password":"short"}`, `{"email":"a@example.com","password":"` + strings.Repeat("x", 73) + `"}`} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest("POST", "/api/auth/register", bytes.NewBufferString(body)))
		if res.Code != 400 {
			t.Fatalf("invalid input: %d", res.Code)
		}
	}
	req := httptest.NewRequest("POST", "http://example.com/api/auth/logout", nil)
	req.Header.Set("Origin", "https://evil.example")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != 403 {
		t.Fatalf("cross origin: %d", res.Code)
	}
}

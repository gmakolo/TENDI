package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

var (
	ErrInvalidInput       = errors.New("invalid input")
	ErrDuplicateEmail     = errors.New("email is already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthenticated    = errors.New("not authenticated")
	ErrNotFound           = errors.New("record not found")
)

const (
	argonTime        uint32 = 3
	argonMemory      uint32 = 64 * 1024
	argonThreads     uint8  = 2
	argonKeyLength   uint32 = 32
	saltLength              = 16
	sessionLength           = 32
	sessionLifetime         = 7 * 24 * time.Hour
	maxPasswordBytes        = 1024
)

// User contains only fields that are safe to return to a client.
type User struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

// Store is the PostgreSQL behavior required by authentication.
type Store interface {
	CreateUser(context.Context, User, string) error
	FindUserByEmail(context.Context, string) (User, string, error)
	CreateSession(context.Context, []byte, string, time.Time) error
	FindUserBySession(context.Context, []byte, time.Time) (User, error)
	DeleteSession(context.Context, []byte) error
}

// Service contains authentication rules and password/session handling.
type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now}
}

func (s *Service) Register(ctx context.Context, fullName, email, password string) (User, error) {
	fullName = strings.TrimSpace(fullName)
	email, err := normalizeEmail(email)
	if err != nil || fullName == "" || len(fullName) > 200 || !utf8.ValidString(fullName) || utf8.RuneCountInString(password) < 8 || len(password) > maxPasswordBytes {
		return User{}, ErrInvalidInput
	}

	passwordHash, err := hashPassword(password)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	id, err := newUUID()
	if err != nil {
		return User{}, fmt.Errorf("create user ID: %w", err)
	}
	user := User{ID: id, FullName: fullName, Email: email}
	if err := s.store.CreateUser(ctx, user, passwordHash); err != nil {
		return User{}, err
	}
	return user, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (User, string, error) {
	normalized, err := normalizeEmail(email)
	if err != nil || len(password) > maxPasswordBytes {
		return User{}, "", ErrInvalidCredentials
	}

	user, passwordHash, err := s.store.FindUserByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_ = verifyPassword(dummyPasswordHash, password)
			return User{}, "", ErrInvalidCredentials
		}
		return User{}, "", err
	}
	if !verifyPassword(passwordHash, password) {
		return User{}, "", ErrInvalidCredentials
	}

	rawToken, tokenHash, err := newSessionToken()
	if err != nil {
		return User{}, "", fmt.Errorf("create session token: %w", err)
	}
	if err := s.store.CreateSession(ctx, tokenHash, user.ID, s.now().Add(sessionLifetime)); err != nil {
		return User{}, "", err
	}
	return user, rawToken, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, hashSessionToken(rawToken))
}

func (s *Service) CurrentUser(ctx context.Context, rawToken string) (User, error) {
	if rawToken == "" {
		return User{}, ErrUnauthenticated
	}
	user, err := s.store.FindUserBySession(ctx, hashSessionToken(rawToken), s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrUnauthenticated
	}
	return user, err
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || len(email) > 254 {
		return "", ErrInvalidInput
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || strings.ContainsAny(email, "\r\n") {
		return "", ErrInvalidInput
	}
	return email, nil
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash)), nil
}

func verifyPassword(encodedHash, password string) bool {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=2" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != saltLength {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) != int(argonKeyLength) {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLength)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

var dummyPasswordHash = func() string {
	salt := make([]byte, saltLength)
	hash := argon2.IDKey([]byte("TENDI login timing protection"), salt, argonTime, argonMemory, argonThreads, argonKeyLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash))
}()

func newSessionToken() (string, []byte, error) {
	token := make([]byte, sessionLength)
	if _, err := rand.Read(token); err != nil {
		return "", nil, err
	}
	rawToken := base64.RawURLEncoding.EncodeToString(token)
	return rawToken, hashSessionToken(rawToken), nil
}

func hashSessionToken(rawToken string) []byte {
	hash := sha256.Sum256([]byte(rawToken))
	return hash[:]
}

func newUUID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16]), nil
}

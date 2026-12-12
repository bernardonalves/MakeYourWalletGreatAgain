package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"mwga/internal/db/gen"
)

const SessionTTL = 30 * 24 * time.Hour

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrNoSession          = errors.New("no valid session")
	ErrInvalidToken       = errors.New("invalid API token")
	ErrTokenNotFound      = errors.New("no API token with that name")
	ErrWrongPassword      = errors.New("the current password is wrong")
	ErrEmptyPassword      = errors.New("the new password is empty")
)

// Compared against when the username doesn't exist, so failed logins take the same time.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy"), bcrypt.DefaultCost)

type User struct {
	ID       int64
	Username string
}

type Service struct {
	db  *sql.DB
	q   *gen.Queries
	now func() time.Time
}

func New(conn *sql.DB) *Service {
	return &Service{db: conn, q: gen.New(conn), now: time.Now}
}

func (s *Service) CreateUser(ctx context.Context, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return errors.New("username and password are required")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.q.CreateUser(ctx, gen.CreateUserParams{
		Username:     username,
		PasswordHash: string(hash),
		CreatedAt:    s.timestamp(s.now()),
	})
	return err
}

// Login checks the password and returns a new session token.
func (s *Service) Login(ctx context.Context, username, password string) (string, time.Time, error) {
	u, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(username))
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return "", time.Time{}, ErrInvalidCredentials
	}
	now := s.now()
	if err := s.q.DeleteExpiredSessions(ctx, s.timestamp(now)); err != nil {
		return "", time.Time{}, err
	}
	token := randomToken()
	expires := now.Add(SessionTTL)
	err = s.q.CreateSession(ctx, gen.CreateSessionParams{
		TokenHash: hash(token),
		UserID:    u.ID,
		ExpiresAt: s.timestamp(expires),
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

func (s *Service) SessionUser(ctx context.Context, token string) (User, error) {
	row, err := s.q.GetSessionUser(ctx, gen.GetSessionUserParams{
		TokenHash: hash(token),
		ExpiresAt: s.timestamp(s.now()),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, err
	}
	return User{ID: row.ID, Username: row.Username}, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.q.DeleteSession(ctx, hash(token))
}

// ChangePassword sets a new password once the current one checks out, and signs
// out the user's other sessions. keep is the token of the session making the change.
func (s *Service) ChangePassword(ctx context.Context, userID int64, keep, current, next string) error {
	old, err := s.q.GetUserPasswordHash(ctx, userID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(old), []byte(current)) != nil {
		return ErrWrongPassword
	}
	if next == "" {
		return ErrEmptyPassword
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	if err := q.SetUserPassword(ctx, gen.SetUserPasswordParams{PasswordHash: string(newHash), ID: userID}); err != nil {
		return err
	}
	if err := q.DeleteOtherSessions(ctx, gen.DeleteOtherSessionsParams{UserID: userID, TokenHash: hash(keep)}); err != nil {
		return err
	}
	return tx.Commit()
}

// APIToken is one of a user's tokens, as listed in Settings (never the token itself).
type APIToken struct {
	Name       string
	CreatedAt  string
	LastUsedAt string // "" if never used
}

// CreateAPIToken makes a token for the user and returns it. Only its hash is stored,
// so it can't be shown again.
func (s *Service) CreateAPIToken(ctx context.Context, userID int64, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("token name is required")
	}
	token := "mwga_" + randomToken()
	err := s.q.CreateAPIToken(ctx, gen.CreateAPITokenParams{
		UserID:    userID,
		Name:      name,
		TokenHash: hash(token),
		CreatedAt: s.timestamp(s.now()),
	})
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return "", fmt.Errorf("there is already a token named %q for this user", name)
	}
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) RevokeAPIToken(ctx context.Context, userID int64, name string) error {
	n, err := s.q.DeleteAPIToken(ctx, gen.DeleteAPITokenParams{UserID: userID, Name: name})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTokenNotFound
	}
	return nil
}

// CheckAPIToken returns the token's owner and records that the token was used.
func (s *Service) CheckAPIToken(ctx context.Context, token string) (User, error) {
	row, err := s.q.GetAPITokenByHash(ctx, hash(token))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalidToken
	}
	if err != nil {
		return User{}, err
	}
	err = s.q.TouchAPIToken(ctx, gen.TouchAPITokenParams{
		LastUsedAt: sql.NullString{String: s.timestamp(s.now()), Valid: true},
		ID:         row.ID,
	})
	return User{ID: row.UserID, Username: row.Username}, err
}

func (s *Service) ListAPITokens(ctx context.Context, userID int64) ([]APIToken, error) {
	rows, err := s.q.ListAPITokens(ctx, userID)
	out := make([]APIToken, len(rows))
	for i, r := range rows {
		out[i] = APIToken{Name: r.Name, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt.String}
	}
	return out, err
}

// UserByName finds a user for the command line.
func (s *Service) UserByName(ctx context.Context, username string) (User, error) {
	u, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(username))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, fmt.Errorf("no user named %q", username)
	}
	return User{ID: u.ID, Username: u.Username}, err
}

func (s *Service) timestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func randomToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

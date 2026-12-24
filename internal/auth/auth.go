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
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"mwga/internal/db/gen"
)

const SessionTTL = 30 * 24 * time.Hour

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrNoSession          = errors.New("no valid session")
	ErrInvalidToken       = errors.New("invalid API token")
	ErrTokenNotFound      = errors.New("no API token with that name")
	ErrTokenNameEmpty     = errors.New("the token name is empty")
	ErrTokenNameTooLong   = fmt.Errorf("the token name is longer than %d characters", maxTokenName)
	ErrTokenExists        = errors.New("there is already a token with that name")
	ErrWrongPassword      = errors.New("the current password is wrong")
	ErrPasswordTooShort   = fmt.Errorf("the password is shorter than %d characters", minPassword)
	ErrPasswordTooLong    = fmt.Errorf("the password is longer than %d bytes", maxPassword)
	ErrUserExists         = errors.New("there is already a user with that name")
	ErrEmptyUsername      = errors.New("the username is empty")
	ErrAdminProtected     = errors.New("the admin's account can't be changed here")
	ErrNoSuchUser         = errors.New("no such user")
)

// PasswordCost is the bcrypt cost of new password hashes. Tests lower it to
// bcrypt.MinCost, about 60 times faster; nothing else changes it.
var PasswordCost = bcrypt.DefaultCost

// dummyHash is compared against when the username doesn't exist, so failed logins
// take the same time. Made on first use, at the same cost as real hashes.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("dummy"), PasswordCost)
	return h
})

type User struct {
	ID       int64
	Username string
	Admin    bool // the household's main account, which manages the others
	Active   bool // a deactivated user can't log in or use API tokens
}

func toUser(id int64, username string, admin, active int64) User {
	return User{ID: id, Username: username, Admin: admin == 1, Active: active == 1}
}

type Service struct {
	db       *sql.DB
	q        *gen.Queries
	now      func() time.Time
	throttle *throttle
}

func New(conn *sql.DB) *Service {
	return &Service{db: conn, q: gen.New(conn), now: time.Now, throttle: newThrottle()}
}

const (
	minPassword = 12 // characters
	maxPassword = 72 // bytes: bcrypt refuses longer passwords
)

// checkPassword is the rule for a password someone chooses. Generated passwords (16
// characters) pass it. Stored passwords are never checked, so older, shorter ones
// still log in.
func checkPassword(p string) error {
	switch {
	case utf8.RuneCountInString(p) < minPassword:
		return ErrPasswordTooShort
	case len(p) > maxPassword:
		return ErrPasswordTooLong
	}
	return nil
}

func (s *Service) CreateUser(ctx context.Context, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return ErrEmptyUsername
	}
	if err := checkPassword(password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), PasswordCost)
	if err != nil {
		return err
	}
	n, err := s.q.CountUsers(ctx)
	if err != nil {
		return err
	}
	_, err = s.q.CreateUser(ctx, gen.CreateUserParams{
		Username:     username,
		PasswordHash: string(hash),
		CreatedAt:    s.timestamp(s.now()),
		IsAdmin:      boolInt(n == 0), // the first user is the household's admin
	})
	if isUnique(err) {
		return ErrUserExists
	}
	return err
}

// Login checks the password and returns a new session token. After freeAttempts
// failures in a row a username waits (TooManyAttemptsError), and when every
// password check slot is taken it returns ErrBusy.
func (s *Service) Login(ctx context.Context, username, password string) (string, time.Time, error) {
	select {
	case s.throttle.slots <- struct{}{}:
		defer func() { <-s.throttle.slots }()
	default:
		return "", time.Time{}, ErrBusy
	}
	key := nameKey(username)
	if err := s.throttle.attempt(key, s.now()); err != nil {
		return "", time.Time{}, err
	}
	u, err := s.q.GetUserByUsername(ctx, strings.TrimSpace(username))
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil || u.Active != 1 {
		return "", time.Time{}, ErrInvalidCredentials
	}
	s.throttle.succeeded(key)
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
	return toUser(row.ID, row.Username, row.IsAdmin, row.Active), nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.q.DeleteSession(ctx, hash(token))
}

// confirmPassword checks the signed-in user's current password, for the changes that
// ask for it again. It is throttled like a login, so a stolen session gets 5 guesses
// and then waits: ErrWrongPassword, a TooManyAttemptsError or ErrBusy.
func (s *Service) confirmPassword(ctx context.Context, userID int64, password string) error {
	select {
	case s.throttle.slots <- struct{}{}:
		defer func() { <-s.throttle.slots }()
	default:
		return ErrBusy
	}
	stored, err := s.q.GetUserPasswordHash(ctx, userID)
	if err != nil {
		return err
	}
	key := idKey(userID)
	if err := s.throttle.attempt(key, s.now()); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) != nil {
		return ErrWrongPassword
	}
	s.throttle.succeeded(key)
	return nil
}

// ChangePassword sets a new password once the current one checks out, and signs
// out the user's other sessions. keep is the token of the session making the change.
func (s *Service) ChangePassword(ctx context.Context, userID int64, keep, current, next string) error {
	if err := s.confirmPassword(ctx, userID, current); err != nil {
		return err
	}
	if err := checkPassword(next); err != nil {
		return err
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), PasswordCost)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(q *gen.Queries) error {
		if err := q.SetUserPassword(ctx, gen.SetUserPasswordParams{PasswordHash: string(newHash), ID: userID}); err != nil {
			return err
		}
		return q.DeleteOtherSessions(ctx, gen.DeleteOtherSessionsParams{UserID: userID, TokenHash: hash(keep)})
	})
}

// APIToken is one of a user's tokens, as listed in Settings (never the token itself).
type APIToken struct {
	Name       string
	CreatedAt  string
	LastUsedAt string // "" if never used
}

const maxTokenName = 64

// CreateAPIToken makes a token for the user and returns it. Only its hash is stored,
// so it can't be shown again.
func (s *Service) CreateAPIToken(ctx context.Context, userID int64, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrTokenNameEmpty
	}
	if utf8.RuneCountInString(name) > maxTokenName {
		return "", ErrTokenNameTooLong
	}
	token := "mwga_" + randomToken()
	err := s.q.CreateAPIToken(ctx, gen.CreateAPITokenParams{
		UserID:    userID,
		Name:      name,
		TokenHash: hash(token),
		CreatedAt: s.timestamp(s.now()),
	})
	if isUnique(err) {
		return "", ErrTokenExists
	}
	if err != nil {
		return "", err
	}
	return token, nil
}

// CreateAPITokenWithPassword is CreateAPIToken for the web app: the user's current
// password must check out first, since a token outlasts the session and a password
// change.
func (s *Service) CreateAPITokenWithPassword(ctx context.Context, userID int64, password, name string) (string, error) {
	if err := s.confirmPassword(ctx, userID, password); err != nil {
		return "", err
	}
	return s.CreateAPIToken(ctx, userID, name)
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
	if row.Active != 1 {
		return User{}, ErrInvalidToken
	}
	err = s.q.TouchAPIToken(ctx, gen.TouchAPITokenParams{
		LastUsedAt: sql.NullString{String: s.timestamp(s.now()), Valid: true},
		ID:         row.ID,
	})
	return toUser(row.UserID, row.Username, row.IsAdmin, row.Active), err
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
	return toUser(u.ID, u.Username, u.IsAdmin, u.Active), err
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

// ListUsers returns the household's users, the admin first.
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.q.ListUsers(ctx)
	out := make([]User, len(rows))
	for i, r := range rows {
		out[i] = toUser(r.ID, r.Username, r.IsAdmin, r.Active)
	}
	return out, err
}

// AddUser creates a user with a random password, returned once.
func (s *Service) AddUser(ctx context.Context, username string) (string, error) {
	if strings.TrimSpace(username) == "" {
		return "", ErrEmptyUsername
	}
	password := randomPassword()
	return password, s.CreateUser(ctx, username, password)
}

// ResetPassword gives a user a new random password, returned once, and ends all
// their sessions. Their API tokens keep working, unless revokeTokens deletes them
// too, as after a suspected break-in.
func (s *Service) ResetPassword(ctx context.Context, userID int64, revokeTokens bool) (string, error) {
	if _, err := s.member(ctx, userID); err != nil {
		return "", err
	}
	password := randomPassword()
	newHash, err := bcrypt.GenerateFromPassword([]byte(password), PasswordCost)
	if err != nil {
		return "", err
	}
	err = s.inTx(ctx, func(q *gen.Queries) error {
		if err := q.SetUserPassword(ctx, gen.SetUserPasswordParams{PasswordHash: string(newHash), ID: userID}); err != nil {
			return err
		}
		if revokeTokens {
			if err := q.DeleteUserAPITokens(ctx, userID); err != nil {
				return err
			}
		}
		return q.DeleteUserSessions(ctx, userID)
	})
	return password, err
}

// RenameUser renames a user from the People page, where the admin is off limits.
func (s *Service) RenameUser(ctx context.Context, userID int64, username string) error {
	if _, err := s.member(ctx, userID); err != nil {
		return err
	}
	return s.rename(ctx, userID, username)
}

// RenameByName renames the user called oldName, the admin included. It backs
// `mwga rename-user`, which only whoever runs the server can use. Logins match
// names in any letter case, so a change of case only changes how the name shows.
func (s *Service) RenameByName(ctx context.Context, oldName, newName string) error {
	u, err := s.UserByName(ctx, oldName)
	if err != nil {
		return err
	}
	return s.rename(ctx, u.ID, newName)
}

func (s *Service) rename(ctx context.Context, userID int64, username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return ErrEmptyUsername
	}
	err := s.q.RenameUser(ctx, gen.RenameUserParams{Username: username, ID: userID})
	if isUnique(err) {
		return ErrUserExists
	}
	return err
}

// SetActive deactivates a user, ending their sessions at once, or activates them again.
func (s *Service) SetActive(ctx context.Context, userID int64, active bool) error {
	if _, err := s.member(ctx, userID); err != nil {
		return err
	}
	return s.inTx(ctx, func(q *gen.Queries) error {
		if err := q.SetUserActive(ctx, gen.SetUserActiveParams{Active: boolInt(active), ID: userID}); err != nil || active {
			return err
		}
		return q.DeleteUserSessions(ctx, userID)
	})
}

// member loads a user the admin may change: anyone but the admin.
func (s *Service) member(ctx context.Context, userID int64) (User, error) {
	r, err := s.q.GetUser(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSuchUser
	}
	if err != nil {
		return User{}, err
	}
	u := toUser(r.ID, r.Username, r.IsAdmin, r.Active)
	if u.Admin {
		return u, ErrAdminProtected
	}
	return u, nil
}

func (s *Service) inTx(ctx context.Context, fn func(q *gen.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// randomPassword is 16 URL-safe characters, for new users and resets.
func randomPassword() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	return base64.RawURLEncoding.EncodeToString(b)
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

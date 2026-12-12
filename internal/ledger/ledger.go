// Package ledger holds the business rules for accounts, transactions, transfers,
// categories and payees. Every write runs in one database transaction.
package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"mwga/internal/db/gen"
)

var ErrNotFound = errors.New("not found")

// ValidationError is a user-facing input problem.
type ValidationError struct {
	Field string
	Msg   string
}

func (e *ValidationError) Error() string { return e.Msg }

func invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

type Ledger struct {
	db  *sql.DB
	now func() time.Time
}

func New(conn *sql.DB) *Ledger {
	return &Ledger{db: conn, now: time.Now}
}

// Today is the current date in the server's time zone.
func (l *Ledger) Today() string {
	return l.now().Format(DateLayout)
}

const DateLayout = "2006-01-02"

func (l *Ledger) q() *gen.Queries { return gen.New(l.db) }

func (l *Ledger) inTx(ctx context.Context, fn func(q *gen.Queries) error) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(gen.New(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// NewID returns a UUIDv7, which sorts by creation time.
func NewID() string { return uuid.Must(uuid.NewV7()).String() }

func (l *Ledger) sortOrder() float64 { return float64(l.now().UnixMilli()) }

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// nullUser stores a user id, or NULL for 0 (unknown).
func nullUser(id int64) sql.NullInt64 {
	return sql.NullInt64{Int64: id, Valid: id != 0}
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func cleanName(field, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", invalid(field, "%s is required", field)
	}
	return name, nil
}

// isUniqueViolation reports a SQLite UNIQUE constraint failure.
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

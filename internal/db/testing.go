package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// OpenTest opens a fresh migrated database in a temp dir, closed when the test ends.
func OpenTest(t testing.TB) *sql.DB {
	t.Helper()
	conn, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

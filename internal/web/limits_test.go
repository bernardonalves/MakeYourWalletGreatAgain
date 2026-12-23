package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"mwga/internal/ledger"
)

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// A multipart body sent to /login, which needs no session, is read only up to the
// limit, and nothing of it reaches the temp directory.
func TestLoginBodyLimit(t *testing.T) {
	ts := newTestServer(t)
	ts.cookie = nil
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	head := "--b\r\nContent-Disposition: form-data; name=\"junk\"; filename=\"junk\"\r\n\r\n"
	body := &countingReader{r: io.MultiReader(strings.NewReader(head), io.LimitReader(zeros{}, 40<<20), strings.NewReader("\r\n--b--\r\n"))}
	req := httptest.NewRequest(http.MethodPost, "/login", body)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	rec := ts.do(t, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
	if body.n > 2<<20 {
		t.Fatalf("read %d bytes of the body, want at most about 1 MB", body.n)
	}
	if files, _ := os.ReadDir(tmp); len(files) != 0 {
		t.Fatalf("%d files spooled to the temp directory", len(files))
	}
}

// Import routes keep their own, larger limits.
func TestImportBodyOverDefaultLimit(t *testing.T) {
	ts := newTestServer(t)
	pad := strings.Repeat("x", 3<<20)
	rec := ts.postFile(t, "/accounts/import", map[string]string{"budget": ledger.DefaultBudget, "pad": pad}, actualExport, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Imported 3 transactions.") {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
}

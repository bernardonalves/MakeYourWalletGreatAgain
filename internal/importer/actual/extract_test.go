package actual

import (
	"archive/zip"
	"bytes"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeZip writes a zip holding db.sqlite with data, whose header claims size bytes
// (len(data) when size is 0).
func writeZip(t *testing.T, data []byte, size uint64) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if size == 0 {
		w, _ := zw.Create("db.sqlite")
		w.Write(data)
	} else {
		w, err := zw.CreateRaw(&zip.FileHeader{Name: "db.sqlite", Method: zip.Store, CRC32: crc32.ChecksumIEEE(data),
			CompressedSize64: uint64(len(data)), UncompressedSize64: size})
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "export.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// The unpacked db.sqlite is capped, so a small zip can't fill the disk.
func TestExtractDBSizeCap(t *testing.T) {
	old := maxExportDB
	maxExportDB = 1024
	t.Cleanup(func() { maxExportDB = old })

	if _, err := extractDB(writeZip(t, make([]byte, 1024), 0), t.TempDir()); err != nil {
		t.Fatalf("at the cap: %v", err)
	}
	if _, err := extractDB(writeZip(t, make([]byte, 1025), 0), t.TempDir()); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("over the cap: got %v", err)
	}

	// A header that claims less than the file holds: archive/zip stops at the claim.
	dir := t.TempDir()
	if _, err := extractDB(writeZip(t, make([]byte, 4096), 100), dir); err == nil {
		t.Fatal("a header claiming 100 bytes for 4096 was accepted")
	}
	if fi, err := os.Stat(filepath.Join(dir, "db.sqlite")); err == nil && fi.Size() > 100 {
		t.Fatalf("wrote %d bytes past a 100-byte claim", fi.Size())
	}
}

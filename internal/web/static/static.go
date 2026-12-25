// Package static embeds the CSS, JavaScript, PWA files and icons.
package static

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
)

//go:embed app.css app.js htmx.min.js sw.js manifest.webmanifest offline.html offline.css icon-180.png icon-192.png icon-512.png logo.png logo-mark.png
var FS embed.FS

var versions = map[string]string{}

func init() {
	entries, _ := FS.ReadDir(".")
	for _, e := range entries {
		b, _ := FS.ReadFile(e.Name())
		sum := sha256.Sum256(b)
		versions[e.Name()] = hex.EncodeToString(sum[:4])
	}
}

// URL returns the file's path with a content hash, so browsers can cache it forever.
func URL(name string) string {
	return "/static/" + name + "?v=" + versions[name]
}

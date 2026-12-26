// Package server is a read-only HTTP server. A request path is only ever
// looked up in a table built at startup; it is never turned into a file path.
package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"path"
	"time"

	"yeongsa/internal/library"
	"yeongsa/internal/subtitle"
)

const csp = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; " +
	"media-src 'self' blob:; connect-src 'self'; manifest-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// maxSubtitle is the largest subtitle file converted in memory.
const maxSubtitle = 4 << 20

var staticTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".webmanifest": "application/manifest+json",
}

type handler func(w http.ResponseWriter, r *http.Request)

// About tells the viewer which version runs and when the library was scanned.
type About struct {
	Version string `json:"version"`
	Updated string `json:"updated"`
}

// NewAbout formats the scan time in the server's chosen time zone.
func NewAbout(version string, scanned time.Time, zone *time.Location) About {
	return About{Version: version, Updated: scanned.In(zone).Format("2 Jan 2006, 15:04 MST")}
}

type server struct {
	routes map[string]handler
}

// New builds the handler. media must not allow escaping its root, which is
// what os.Root provides.
func New(lib *library.Library, media, static fs.FS, about About) (http.Handler, error) {
	s := &server{routes: map[string]handler{}}

	err := fs.WalkDir(static, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ctype, ok := staticTypes[path.Ext(name)]
		if !ok {
			return nil // licenses and notes are not served
		}
		data, err := fs.ReadFile(static, name)
		if err != nil {
			return err
		}
		h := memory(ctype, data)
		s.routes["/"+name] = h
		if name == "index.html" {
			s.routes["/"] = h
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	catalog, err := json.Marshal(struct {
		library.Catalog
		About About `json:"about"`
	}{lib.Catalog, about})
	if err != nil {
		return nil, err
	}
	s.routes["/catalog.json"] = memory("application/json", catalog)
	s.routes["/healthz"] = memory("text/plain; charset=utf-8", []byte("ok\n"))

	for url, asset := range lib.Assets {
		if asset.VTT {
			s.routes[url] = vtt(media, asset)
		} else {
			s.routes[url] = file(media, asset)
		}
	}
	return s, nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	route, ok := s.routes[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	route(w, r)
}

// memory serves bytes held in RAM, with an ETag so browsers can revalidate.
func memory(ctype string, data []byte) handler {
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", etag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}
}

func file(media fs.FS, asset library.Asset) handler {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := media.Open(asset.File)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		content, seekable := f.(io.ReadSeeker)
		if err != nil || !info.Mode().IsRegular() || !seekable {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", asset.Type)
		w.Header().Set("Cache-Control", "private, no-cache")
		http.ServeContent(w, r, "", info.ModTime(), content)
	}
}

func vtt(media fs.FS, asset library.Asset) handler {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := media.Open(asset.File)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		srt, err := io.ReadAll(io.LimitReader(f, maxSubtitle))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", asset.Type)
		w.Header().Set("Cache-Control", "private, no-cache")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(subtitle.ToVTT(srt)))
	}
}

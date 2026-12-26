package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"yeongsa/internal/library"
)

// newTestServer scans a real folder so that symlink rules are exercised.
func newTestServer(t *testing.T) (http.Handler, *library.Library, string) {
	t.Helper()
	tmp := t.TempDir()
	media := filepath.Join(tmp, "media")
	write := func(name, data string) {
		p := filepath.Join(media, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("movies/A (2001)/A (2001).mp4", "0123456789")
	write("movies/A (2001)/A (2001).srt", "1\n00:00:01,000 --> 00:00:02,000\nhi\n")
	write("movies/A (2001)/secret.txt", "private")
	write("movies/Evil/placeholder.txt", "x")
	if err := os.WriteFile(filepath.Join(tmp, "outside.mp4"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(tmp, "outside.mp4"), filepath.Join(media, "movies", "Evil", "Evil.mp4")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(media)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	lib := library.Build(root.FS())
	static := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html>home")},
		"js/app.js":  {Data: []byte("export {}")},
	}
	about := NewAbout("9.9.9", time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC), time.UTC)
	h, err := New(lib, root.FS(), static, about)
	if err != nil {
		t.Fatal(err)
	}
	return h, lib, media
}

func do(h http.Handler, method, target string, header ...string) *http.Response {
	r := httptest.NewRequest(method, "http://example.test/", nil)
	r.URL.Path = target
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func body(t *testing.T, r *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestServesPagesCatalogAndMedia(t *testing.T) {
	h, lib, _ := newTestServer(t)
	if len(lib.Catalog.Movies) != 1 {
		t.Fatalf("the symlink leaving the media folder was followed: %+v", lib.Catalog.Movies)
	}
	m := lib.Catalog.Movies[0]

	for path, want := range map[string]struct{ ctype, body string }{
		"/":                {"text/html; charset=utf-8", "<!doctype html>home"},
		"/js/app.js":       {"text/javascript; charset=utf-8", "export {}"},
		"/healthz":         {"text/plain; charset=utf-8", "ok\n"},
		m.Video.URL:        {"video/mp4", "0123456789"},
		m.Subtitles[0].URL: {"text/vtt; charset=utf-8", "WEBVTT\n\n1\n00:00:01.000 --> 00:00:02.000\nhi\n"},
	} {
		res := do(h, "GET", path)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != want.ctype || body(t, res) != want.body {
			t.Errorf("GET %s: status %d type %q", path, res.StatusCode, res.Header.Get("Content-Type"))
		}
	}

	var got library.Catalog
	if err := json.Unmarshal([]byte(body(t, do(h, "GET", "/catalog.json"))), &got); err != nil || len(got.Movies) != 1 {
		t.Errorf("catalog: %v %+v", err, got)
	}
}

func TestRangeAndHead(t *testing.T) {
	h, lib, _ := newTestServer(t)
	url := lib.Catalog.Movies[0].Video.URL
	res := do(h, "GET", url, "Range", "bytes=2-4")
	if res.StatusCode != 206 || body(t, res) != "234" {
		t.Errorf("range: %d", res.StatusCode)
	}
	res = do(h, "HEAD", url)
	if res.StatusCode != 200 || res.Header.Get("Content-Length") != "10" || body(t, res) != "" {
		t.Errorf("head: %d %q", res.StatusCode, res.Header.Get("Content-Length"))
	}
}

func TestOnlyGetAndHead(t *testing.T) {
	h, _, _ := newTestServer(t)
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE", "CONNECT", "PROPFIND"} {
		res := do(h, method, "/")
		if res.StatusCode != 405 || res.Header.Get("Allow") != "GET, HEAD" {
			t.Errorf("%s: %d", method, res.StatusCode)
		}
	}
}

func TestNothingOutsideTheIndex(t *testing.T) {
	h, _, _ := newTestServer(t)
	for _, p := range []string{
		"/../outside.mp4",
		"/v/../../outside.mp4",
		"/v/..%2f..%2foutside.mp4",
		"/movies/A (2001)/A (2001).mp4",
		"/movies/A (2001)/secret.txt",
		"/media/movies/A (2001)/secret.txt",
		"/etc/passwd",
		"//etc/passwd",
		"/v/",
		"/js",
		"/js/",
		"/index.html/",
		"/catalog.json/",
		"/v/" + library.ID("movies/Evil/Evil.mp4"),
	} {
		if res := do(h, "GET", p); res.StatusCode != 404 {
			t.Errorf("GET %q: %d", p, res.StatusCode)
		}
	}
}

func TestSymlinkSwappedAfterStartIsRefused(t *testing.T) {
	h, lib, media := newTestServer(t)
	file := filepath.Join(media, "movies", "A (2001)", "A (2001).mp4")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", file); err != nil {
		t.Fatal(err)
	}
	if res := do(h, "GET", lib.Catalog.Movies[0].Video.URL); res.StatusCode != 404 {
		t.Errorf("status %d", res.StatusCode)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	h, _, _ := newTestServer(t)
	for _, res := range []*http.Response{do(h, "GET", "/"), do(h, "GET", "/nope"), do(h, "POST", "/")} {
		for name, want := range map[string]string{
			"X-Content-Type-Options":       "nosniff",
			"Referrer-Policy":              "no-referrer",
			"X-Robots-Tag":                 "noindex, nofollow",
			"Cross-Origin-Resource-Policy": "same-origin",
		} {
			if got := res.Header.Get(name); got != want {
				t.Errorf("%d %s = %q", res.StatusCode, name, got)
			}
		}
		csp := res.Header.Get("Content-Security-Policy")
		for _, part := range []string{"default-src 'none'", "script-src 'self';", "media-src 'self' blob:", "frame-ancestors 'none'"} {
			if !strings.Contains(csp, part) {
				t.Errorf("CSP lacks %q: %q", part, csp)
			}
		}
		if strings.Contains(csp, "unsafe") {
			t.Errorf("CSP allows unsafe: %q", csp)
		}
	}
}

func TestRevalidation(t *testing.T) {
	h, _, _ := newTestServer(t)
	first := do(h, "GET", "/catalog.json")
	etag := first.Header.Get("ETag")
	if etag == "" || first.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("headers %v", first.Header)
	}
	if res := do(h, "GET", "/catalog.json", "If-None-Match", etag); res.StatusCode != 304 {
		t.Errorf("status %d", res.StatusCode)
	}
}

func TestCatalogSaysVersionAndWhenItWasScanned(t *testing.T) {
	h, _, _ := newTestServer(t)
	var got struct {
		About About `json:"about"`
	}
	if err := json.Unmarshal([]byte(body(t, do(h, "GET", "/catalog.json"))), &got); err != nil {
		t.Fatal(err)
	}
	if got.About != (About{Version: "9.9.9", Updated: "2 Jan 2026, 03:04 UTC"}) {
		t.Errorf("about = %+v", got.About)
	}
}

func TestScanTimeIsShownInTheChosenZone(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	got := NewAbout("1", time.Date(2026, 12, 26, 20, 30, 0, 0, time.UTC), seoul).Updated
	if got != "27 Dec 2026, 05:30 KST" {
		t.Errorf("updated = %q", got)
	}
}

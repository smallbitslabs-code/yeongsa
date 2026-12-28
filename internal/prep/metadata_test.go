package prep

import (
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yeongsa/internal/library"
	"yeongsa/internal/tmdb"
)

const token = "test-token-value"

func fakeTMDB(t *testing.T, requests *[]string) *tmdb.Client {
	t.Helper()
	replies := map[string]string{
		"/3/search/movie?primary_release_year=2010&query=Big+Trip": `{"results":[{"id":1},{"id":2}]}`,
		"/3/movie/1": `{"title":"The Big Trip","release_date":"2010-07-01","poster_path":"/p1.jpg","backdrop_path":"/b1.jpg"}`,
		"/3/movie/7": `{"title":"Seven","release_date":"1995-01-01","poster_path":"/../../etc/passwd"}`,
		"/3/find/tt0000009?external_source=imdb_id":           `{"movie_results":[{"id":1}],"tv_results":[]}`,
		"/3/search/movie?query=Home+Video":                    `{"results":[]}`,
		"/3/search/tv?first_air_date_year=2008&query=My+Show": `{"results":[{"id":5}]}`,
		"/3/tv/5":          `{"name":"My Show!","first_air_date":"2008-01-01","last_air_date":"2012-05-05","status":"Ended","poster_path":"/s.jpg"}`,
		"/3/tv/5/season/1": `{"episodes":[{"episode_number":1,"name":"Pilot"},{"episode_number":2,"name":"Second"}]}`,
		"/img/w500/p1.jpg": "poster-1", "/img/w1280/b1.jpg": "backdrop-1", "/img/w500/s.jpg": "poster-s",
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Path
		if r.URL.RawQuery != "" {
			key += "?" + r.URL.RawQuery
		}
		*requests = append(*requests, key)
		if strings.HasPrefix(key, "/3/") && r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := replies[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return &tmdb.Client{Token: token, API: s.URL + "/3", Images: s.URL + "/img", HTTP: s.Client()}
}

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// metadata runs only the artwork step, so no real videos are needed.
func metadata(t *testing.T, media string, client *tmdb.Client) string {
	t.Helper()
	var out strings.Builder
	root, err := os.OpenRoot(media)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := &runner{Config: Config{Media: media, TMDB: client, Log: log.New(&out, "", 0)}, root: root}
	tree := library.Discover(root.FS())
	for _, f := range tree.Movies {
		r.movieInfo(context.Background(), f)
	}
	for _, f := range tree.Shows {
		r.showInfo(context.Background(), f)
	}
	return out.String()
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func info(t *testing.T, dir string) library.Info {
	t.Helper()
	var i library.Info
	library.ReadJSON(os.DirFS(dir), "info.json", &i)
	return i
}

func TestMovieByNameAndYear(t *testing.T) {
	media := t.TempDir()
	dir := filepath.Join(media, "movies", "Big Trip (2010)")
	put(t, filepath.Join(dir, "a.mp4"), "v")
	var requests []string
	client := fakeTMDB(t, &requests)
	metadata(t, media, client)

	if got := read(t, filepath.Join(dir, "poster.jpg")); got != "poster-1" {
		t.Errorf("poster = %q", got)
	}
	if got := read(t, filepath.Join(dir, "backdrop.jpg")); got != "backdrop-1" {
		t.Errorf("backdrop = %q", got)
	}
	if i := info(t, dir); i.Title != "The Big Trip" || i.Year != 2010 || i.TMDbID != 1 {
		t.Errorf("info = %+v", i)
	}

	requests = nil
	metadata(t, media, client)
	if len(requests) != 0 {
		t.Errorf("second run downloaded again: %v", requests)
	}
}

func TestYourOwnFilesAreNeverOverwritten(t *testing.T) {
	media := t.TempDir()
	dir := filepath.Join(media, "movies", "Anything [tt0000009]")
	put(t, filepath.Join(dir, "a.mp4"), "v")
	put(t, filepath.Join(dir, "poster.png"), "mine")
	put(t, filepath.Join(dir, "info.json"), `{"title":"My title"}`)
	var requests []string
	metadata(t, media, fakeTMDB(t, &requests))

	if read(t, filepath.Join(dir, "poster.png")) != "mine" || info(t, dir).Title != "My title" {
		t.Error("own files changed")
	}
	if _, err := os.Stat(filepath.Join(dir, "poster.jpg")); err == nil {
		t.Error("added a second poster")
	}
	if read(t, filepath.Join(dir, "backdrop.jpg")) != "backdrop-1" {
		t.Error("missing backdrop was not fetched")
	}
}

func TestShowWithEpisodeTitles(t *testing.T) {
	media := t.TempDir()
	dir := filepath.Join(media, "tv", "My Show (2008)")
	put(t, filepath.Join(dir, "Season 1", "S01E01.mp4"), "v")
	var requests []string
	client := fakeTMDB(t, &requests)
	metadata(t, media, client)
	i := info(t, dir)
	if i.Title != "My Show!" || i.EndYear != 2012 || i.Ongoing || i.Episodes["S01E01"].Title != "Pilot" {
		t.Errorf("info = %+v", i)
	}

	// A new episode is picked up on the next run.
	put(t, filepath.Join(dir, "Season 1", "S01E02.mp4"), "v")
	metadata(t, media, client)
	if info(t, dir).Episodes["S01E02"].Title != "Second" {
		t.Errorf("episodes = %+v", info(t, dir).Episodes)
	}
}

func TestNoMatchLeavesTheFolderAlone(t *testing.T) {
	media := t.TempDir()
	dir := filepath.Join(media, "movies", "Home Video")
	put(t, filepath.Join(dir, "a.mp4"), "v")
	var requests []string
	logged := metadata(t, media, fakeTMDB(t, &requests))
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || !strings.Contains(logged, "no match") {
		t.Errorf("entries %v, log %q", entries, logged)
	}
}

func TestImagePathFromTheAPIIsChecked(t *testing.T) {
	media := t.TempDir()
	dir := filepath.Join(media, "movies", "X [tmdb-7]")
	put(t, filepath.Join(dir, "a.mp4"), "v")
	var requests []string
	metadata(t, media, fakeTMDB(t, &requests))
	for _, r := range requests {
		if strings.Contains(r, "passwd") {
			t.Errorf("requested %s", r)
		}
	}
}

func TestOutageIsNotFatalAndTheTokenIsNotLogged(t *testing.T) {
	media := t.TempDir()
	put(t, filepath.Join(media, "movies", "Big Trip (2010)", "a.mp4"), "v")
	put(t, filepath.Join(media, "movies", "Other (2011)", "a.mp4"), "v")
	down := &tmdb.Client{Token: token, API: "http://127.0.0.1:1/3", Images: "http://127.0.0.1:1", HTTP: http.DefaultClient}
	logged := metadata(t, media, down)
	if logged == "" || strings.Contains(logged, token) {
		t.Errorf("log = %q", logged)
	}
}

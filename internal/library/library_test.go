package library

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func TestBuildMovie(t *testing.T) {
	lib := Build(fstest.MapFS{
		"movies/Big Trip (2020) [tmdb-9]/Big Trip (2020).mp4":    file("video"),
		"movies/Big Trip (2020) [tmdb-9]/Big Trip (2020).en.srt": file("1"),
		"movies/Big Trip (2020) [tmdb-9]/poster.jpg":             file("jpg"),
		"movies/Big Trip (2020) [tmdb-9]/backdrop.png":           file("png"),
		"movies/Empty (2000)/notes.txt":                          file("x"),
	})
	if len(lib.Catalog.Movies) != 1 {
		t.Fatalf("movies = %+v", lib.Catalog.Movies)
	}
	m := lib.Catalog.Movies[0]
	if m.Title != "Big Trip" || m.Year != 2020 {
		t.Errorf("title/year = %q %d", m.Title, m.Year)
	}
	if m.Video.Type != "file" || m.Video.URL != "/v/"+m.ID {
		t.Errorf("video = %+v", m.Video)
	}
	if a := lib.Assets[m.Video.URL]; a.File != "movies/Big Trip (2020) [tmdb-9]/Big Trip (2020).mp4" || a.Type != "video/mp4" {
		t.Errorf("video asset = %+v", a)
	}
	if a := lib.Assets[m.Poster]; a.Type != "image/jpeg" {
		t.Errorf("poster asset = %+v (%q)", a, m.Poster)
	}
	if a := lib.Assets[m.Backdrop]; a.Type != "image/png" {
		t.Errorf("backdrop asset = %+v (%q)", a, m.Backdrop)
	}
	if len(m.Subtitles) != 1 || m.Subtitles[0].Lang != "en" {
		t.Fatalf("subtitles = %+v", m.Subtitles)
	}
	if a := lib.Assets[m.Subtitles[0].URL]; !a.VTT || !strings.HasPrefix(a.Type, "text/vtt") {
		t.Errorf("subtitle asset = %+v", a)
	}
}

func TestBuildShowSortsSeasonsNumerically(t *testing.T) {
	lib := Build(fstest.MapFS{
		"tv/Show (2008)/Season 13/Show S13E01.mp4":          file("a"),
		"tv/Show (2008)/Season 2/Show S02E02.mp4":           file("a"),
		"tv/Show (2008)/Season 2/Show S02E01 - Return.mp4":  file("a"),
		"tv/Show (2008)/Specials/Show S00E01.mp4":           file("a"),
		"tv/Show (2008)/Show S01E01.mp4":                    file("a"),
		"tv/Show (2008)/info.json":                          file(`{"title":"The Show","endYear":2012,"episodes":{"S02E02":{"title":"Home"}}}`),
		"tv/Show (2008)/Season 2/not-an-episode-at-all.mp4": file("a"),
	})
	if len(lib.Catalog.Shows) != 1 {
		t.Fatalf("shows = %+v", lib.Catalog.Shows)
	}
	s := lib.Catalog.Shows[0]
	if s.Title != "The Show" || s.Year != 2008 || s.EndYear != 2012 {
		t.Errorf("show = %q %d %d", s.Title, s.Year, s.EndYear)
	}
	var order []int
	for _, season := range s.Seasons {
		order = append(order, season.Number)
	}
	if got, want := jsonString(order), "[1,2,13,0]"; got != want {
		t.Errorf("season order = %s, want %s", got, want)
	}
	two := s.Seasons[1].Episodes
	if len(two) != 2 || two[0].Title != "Return" || two[1].Title != "Home" {
		t.Errorf("season 2 = %+v", two)
	}
	if s.Seasons[0].Episodes[0].Title != "" {
		t.Errorf("untitled episode got %q", s.Seasons[0].Episodes[0].Title)
	}
}

func TestBuildUsesPrepOutput(t *testing.T) {
	info := func(mode string, size int) *fstest.MapFile {
		b, _ := json.Marshal(PrepInfo{Version: PrepVersion, Mode: mode, Size: int64(size), Duration: 61,
			Subtitles: []PrepSubtitle{{File: "sub.fr.srt", Lang: "fr"}}})
		return &fstest.MapFile{Data: b}
	}
	lib := Build(fstest.MapFS{
		"movies/A/A.mkv":                     file("12345"),
		"movies/A/.prep/A/media.json":        info(ModeRemux, 5),
		"movies/A/.prep/A/video.mp4":         file("out"),
		"movies/A/.prep/A/sub.fr.srt":        file("1"),
		"movies/B/B.mp4":                     file("12345"),
		"movies/B/.prep/B/media.json":        info(ModeHLS, 5),
		"movies/B/.prep/B/hls/master.m3u8":   file("#EXTM3U"),
		"movies/B/.prep/B/hls/stream_0.m3u8": file("#EXTM3U"),
		"movies/B/.prep/B/hls/stream_0.m4s":  file("x"),
		"movies/B/.prep/B/hls/secret.txt":    file("x"),
		"movies/C/C.mp4":                     file("12345"),
		"movies/C/.prep/C/media.json":        info(ModeUnsupported, 5),
		"movies/D/D.mkv":                     file("12345"),
		"movies/E/E.mp4":                     file("changed since prep"),
		"movies/E/.prep/E/media.json":        info(ModeRemux, 5),
		"movies/E/.prep/E/video.mp4":         file("stale"),
	})
	got := map[string]Movie{}
	for _, m := range lib.Catalog.Movies {
		got[m.Title] = m
	}
	if len(got) != 3 {
		t.Fatalf("want A, B, E; got %+v", lib.Catalog.Movies)
	}
	a := got["A"]
	if a.Duration != 61 || lib.Assets[a.Video.URL].File != "movies/A/.prep/A/video.mp4" {
		t.Errorf("remux = %+v", a)
	}
	if len(a.Subtitles) != 1 || a.Subtitles[0].Lang != "fr" {
		t.Errorf("extracted subtitles = %+v", a.Subtitles)
	}
	b := got["B"]
	if b.Video.Type != "hls" || b.Video.URL != "/hls/"+b.ID+"/master.m3u8" {
		t.Errorf("hls = %+v", b.Video)
	}
	for _, n := range []string{"master.m3u8", "stream_0.m3u8", "stream_0.m4s"} {
		if _, ok := lib.Assets["/hls/"+b.ID+"/"+n]; !ok {
			t.Errorf("missing hls asset %s", n)
		}
	}
	if _, ok := lib.Assets["/hls/"+b.ID+"/secret.txt"]; ok {
		t.Error("unexpected file type served from hls folder")
	}
	if e := got["E"]; lib.Assets[e.Video.URL].File != "movies/E/E.mp4" {
		t.Errorf("stale prep output used: %+v", lib.Assets[e.Video.URL])
	}
	if len(lib.Skipped) != 2 {
		t.Errorf("skipped = %v", lib.Skipped)
	}
}

func TestIDStableAndOpaque(t *testing.T) {
	a, b := ID("movies/A/A.mp4"), ID("movies/B/B.mp4")
	if a != ID("movies/A/A.mp4") || a == b || len(a) != 16 || strings.ContainsAny(a, "/.") {
		t.Errorf("ids %q %q", a, b)
	}
}

func TestEmptyCatalogHasArrays(t *testing.T) {
	if got := jsonString(Build(fstest.MapFS{}).Catalog); got != `{"movies":[],"shows":[]}` {
		t.Errorf("catalog = %s", got)
	}
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

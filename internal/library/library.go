// Package library builds the read-only catalog of what is in the media folder,
// and the list of every file the web server is allowed to serve.
package library

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"slices"
	"strings"

	"yeongsa/internal/naming"
)

// Video says how the browser should play something. Type is "file" or "hls".
type Video struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

// Subtitle is one selectable subtitle track.
type Subtitle struct {
	URL   string `json:"url"`
	Lang  string `json:"lang,omitempty"`
	Label string `json:"label,omitempty"`
}

// Playable is the part shared by movies and episodes.
type Playable struct {
	ID        string     `json:"id"`
	Duration  float64    `json:"duration,omitempty"`
	Video     Video      `json:"video"`
	Subtitles []Subtitle `json:"subtitles,omitempty"`
}

// Art is the pictures of a movie or show.
type Art struct {
	Poster   string `json:"poster,omitempty"`
	Backdrop string `json:"backdrop,omitempty"`
}

type Movie struct {
	Playable
	Art
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
}

type Episode struct {
	Playable
	Number int    `json:"number"`
	Title  string `json:"title,omitempty"`
}

type Season struct {
	Number   int       `json:"number"`
	Episodes []Episode `json:"episodes"`
}

type Show struct {
	Art
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Year    int      `json:"year,omitempty"`
	EndYear int      `json:"endYear,omitempty"`
	Ongoing bool     `json:"ongoing,omitempty"`
	Seasons []Season `json:"seasons"`
}

// Catalog is served as /catalog.json.
type Catalog struct {
	Movies []Movie `json:"movies"`
	Shows  []Show  `json:"shows"`
}

// Asset is one file the server may send.
type Asset struct {
	File string // relative to the media root
	Type string // Content-Type
	VTT  bool   // File is SubRip and is converted to WebVTT
}

// Library is the result of one scan.
type Library struct {
	Catalog Catalog
	Assets  map[string]Asset // keyed by URL path
	Skipped []string         // videos that are not offered, with the reason
}

// ID is a stable, opaque name for a path. Watch progress is keyed by it.
func ID(p string) string {
	sum := sha256.Sum256([]byte(p))
	return hex.EncodeToString(sum[:8])
}

var hlsTypes = map[string]string{
	".m3u8": "application/vnd.apple.mpegurl",
	".m4s":  "video/iso.segment",
	".mp4":  "video/mp4",
}

var videoTypes = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".webm": "video/webm",
}

// Build scans the media root.
func Build(fsys fs.FS) *Library {
	lib := &Library{
		Catalog: Catalog{Movies: []Movie{}, Shows: []Show{}},
		Assets:  map[string]Asset{},
	}
	tree := Discover(fsys)
	for _, f := range tree.Movies {
		lib.addMovie(fsys, f)
	}
	for _, f := range tree.Shows {
		lib.addShow(fsys, f)
	}
	slices.SortFunc(lib.Catalog.Movies, func(a, b Movie) int { return compareTitles(a.Title, b.Title) })
	slices.SortFunc(lib.Catalog.Shows, func(a, b Show) int { return compareTitles(a.Title, b.Title) })
	return lib
}

func compareTitles(a, b string) int {
	return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
}

// describe merges the folder name with info.json, which wins.
func describe(fsys fs.FS, f Folder) (title string, info Info) {
	ReadJSON(fsys, path.Join(f.Dir, "info.json"), &info)
	parsed := naming.ParseTitle(f.Name)
	title = cmp.Or(info.Title, parsed.Name)
	info.Year = cmp.Or(info.Year, parsed.Year)
	return title, info
}

func (lib *Library) addMovie(fsys fs.FS, f Folder) {
	p, ok := lib.playable(fsys, f.Videos[0])
	if !ok {
		return
	}
	title, info := describe(fsys, f)
	lib.Catalog.Movies = append(lib.Catalog.Movies, Movie{
		Playable: p,
		Art:      lib.art(fsys, f.Dir),
		Title:    title,
		Year:     info.Year,
	})
}

func (lib *Library) addShow(fsys fs.FS, f Folder) {
	title, info := describe(fsys, f)
	seasons := map[int]map[int]Episode{}
	for _, v := range f.Videos {
		season, number := v.Episode.Season, v.Episode.Number
		if _, dup := seasons[season][number]; dup {
			lib.skip(v.Path, "another file has the same episode number")
			continue
		}
		p, ok := lib.playable(fsys, v)
		if !ok {
			continue
		}
		if seasons[season] == nil {
			seasons[season] = map[int]Episode{}
		}
		seasons[season][number] = Episode{
			Playable: p,
			Number:   number,
			Title:    cmp.Or(info.Episodes[EpisodeKey(season, number)].Title, v.Episode.Title),
		}
	}
	if len(seasons) == 0 {
		return
	}
	show := Show{
		Art:     lib.art(fsys, f.Dir),
		ID:      ID(f.Dir),
		Title:   title,
		Year:    info.Year,
		EndYear: info.EndYear,
		Ongoing: info.Ongoing,
	}
	for number, episodes := range seasons {
		s := Season{Number: number}
		for _, e := range episodes {
			s.Episodes = append(s.Episodes, e)
		}
		slices.SortFunc(s.Episodes, func(a, b Episode) int { return cmp.Compare(a.Number, b.Number) })
		show.Seasons = append(show.Seasons, s)
	}
	// Numeric order, with specials (season 0) last.
	rank := func(n int) int {
		if n == 0 {
			return int(^uint(0) >> 1)
		}
		return n
	}
	slices.SortFunc(show.Seasons, func(a, b Season) int { return cmp.Compare(rank(a.Number), rank(b.Number)) })
	lib.Catalog.Shows = append(lib.Catalog.Shows, show)
}

func (lib *Library) skip(file, reason string) {
	lib.Skipped = append(lib.Skipped, file+": "+reason)
}

// playable works out what to serve for one video and registers its files.
func (lib *Library) playable(fsys fs.FS, v VideoFile) (Playable, bool) {
	p := Playable{ID: ID(v.Path)}
	prep := PrepDir(v.Path)

	var info PrepInfo
	if !ReadJSON(fsys, path.Join(prep, "media.json"), &info) || info.Version != PrepVersion || info.Size != v.Size {
		info = PrepInfo{Mode: ModeDirect}
	}
	p.Duration = info.Duration

	switch info.Mode {
	case ModeUnsupported:
		lib.skip(v.Path, "browsers cannot play this format")
		return p, false
	case ModeHLS:
		if !lib.addHLS(fsys, p.ID, path.Join(prep, "hls")) {
			lib.skip(v.Path, "HLS files are missing, run prep again")
			return p, false
		}
		p.Video = Video{Type: "hls", URL: "/hls/" + p.ID + "/master.m3u8"}
	default:
		file := v.Path
		if info.Mode == ModeRemux {
			file = path.Join(prep, "video.mp4")
		}
		ctype, ok := videoTypes[strings.ToLower(path.Ext(file))]
		if !ok {
			lib.skip(v.Path, "run prep to convert this container to MP4")
			return p, false
		}
		if !isFile(fsys, file) {
			lib.skip(v.Path, "generated video is missing, run prep again")
			return p, false
		}
		p.Video = Video{Type: "file", URL: "/v/" + p.ID}
		lib.Assets[p.Video.URL] = Asset{File: file, Type: ctype}
	}

	// Subtitles next to the video, then the ones prep extracted.
	dir, base := path.Dir(v.Path), path.Base(v.Path)
	for _, e := range entries(fsys, dir) {
		if lang, ok := naming.SubtitleLang(base, e.Name()); ok && e.Mode().IsRegular() {
			p.Subtitles = append(p.Subtitles, lib.addSubtitle(path.Join(dir, e.Name()), lang, ""))
		}
	}
	for _, s := range info.Subtitles {
		file := path.Join(prep, path.Base(s.File))
		if isFile(fsys, file) {
			p.Subtitles = append(p.Subtitles, lib.addSubtitle(file, s.Lang, s.Label))
		}
	}
	return p, true
}

func (lib *Library) addSubtitle(file, lang, label string) Subtitle {
	url := "/sub/" + ID(file) + ".vtt"
	lib.Assets[url] = Asset{File: file, Type: "text/vtt; charset=utf-8", VTT: true}
	return Subtitle{URL: url, Lang: lang, Label: label}
}

func (lib *Library) addHLS(fsys fs.FS, id, dir string) bool {
	if !isFile(fsys, path.Join(dir, "master.m3u8")) {
		return false
	}
	for _, e := range entries(fsys, dir) {
		if ctype, ok := hlsTypes[path.Ext(e.Name())]; ok && e.Mode().IsRegular() {
			lib.Assets["/hls/"+id+"/"+e.Name()] = Asset{File: path.Join(dir, e.Name()), Type: ctype}
		}
	}
	return true
}

func (lib *Library) art(fsys fs.FS, dir string) Art {
	find := func(name string) string {
		for _, c := range []struct{ ext, ctype string }{
			{".jpg", "image/jpeg"}, {".jpeg", "image/jpeg"}, {".png", "image/png"},
		} {
			file := path.Join(dir, name+c.ext)
			if isFile(fsys, file) {
				url := "/img/" + ID(file)
				lib.Assets[url] = Asset{File: file, Type: c.ctype}
				return url
			}
		}
		return ""
	}
	return Art{Poster: find("poster"), Backdrop: find("backdrop")}
}

func isFile(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.Mode().IsRegular()
}
